package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The starter remains independently buildable. Only an opted-in shop
// invokes the registered payment-options skill, through its JSON interface.
type paymentOption struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Link  string `json:"link,omitempty"`
	Text  string `json:"text,omitempty"`
}

type paymentSettings struct {
	options []paymentOption
	stripe  string
	hold    time.Duration
	busy    map[string]bool
}

func (p *paymentSettings) offersCash() bool {
	return p != nil && slices.ContainsFunc(p.options, func(o paymentOption) bool { return o.Kind == "cash" })
}

type paymentRecord struct {
	Unavailable string `json:",omitempty"`
	Stripe      string `json:",omitempty"`
	Expires     time.Time
	Reference   string `json:",omitempty"`
	Warning     string `json:",omitempty"`
	Relisted    bool   `json:",omitempty"`
	Started     bool   `json:",omitempty"`
}

const secondPaymentWarning = "Stripe reported a second payment for this order."

const linkAccountMismatch = "The key belongs to another Stripe account than this link. Put the old key back, or close the link in Stripe and then release the order by hand."

func (p paymentRecord) CanRelease() bool {
	return p.Reference == "" && p.Warning == linkAccountMismatch
}

type paymentReply struct {
	Status, Payment string
	Option          *paymentOption
}

type buyerReceipt struct {
	*pickupReceipt
	Options         []paymentOption `json:"payment_options,omitempty"`
	MessageForBuyer string          `json:"payment_message,omitempty"`
	Expires         string          `json:"expires_at,omitempty"`
}

type createRefusal struct{ error }

func runPayment(shopID, mode string, out any, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	argv := []string{"payment-options"}
	if mode == "test" {
		argv = []string{"secret", "exec", "payment-options/stripe=PAYMENT_KEY", "--", "bashy", "payment-options"}
	}
	c := exec.CommandContext(ctx, "bashy", append(argv, args...)...)
	c.Env = append(os.Environ(), "PAYMENT_SHOP="+shopID)
	c.WaitDelay = time.Second
	b, e := c.Output()
	if exit, ok := e.(*exec.ExitError); ok {
		// The vault runner can append diagnostics to the child's stderr.
		// Only forward messages from the skill's public error vocabulary.
		for _, line := range bytes.Split(exit.Stderr, []byte("\n")) {
			var failure struct {
				Error         string
				CreateRefused bool `json:"create_refused"`
			}
			if json.Unmarshal(line, &failure) == nil && publicPaymentError(failure.Error) {
				message := failure.Error
				if message == "unknown result: check Stripe and retry the same request to reconcile" {
					message = "Payment uncertain, so check Stripe before retrying this request."
				}
				err := errors.New(message)
				if failure.CreateRefused && len(args) > 0 && args[0] == "create" {
					return createRefusal{err}
				}
				return err
			}
		}
	}
	if e != nil || json.Unmarshal(b, out) != nil {
		return errors.New("The payment check failed, so review the order on Staff and try again.")
	}
	return nil
}

func publicPaymentError(message string) bool {
	switch message {
	case linkAccountMismatch,
		"The Stripe link has conflicting reservation details that need owner review.",
		"The Stripe payment total does not match the order total.",
		"The Stripe payment currency does not match the order currency.",
		secondPaymentWarning,
		"Stripe returned an unexpected result that needs owner review.",
		"unknown result: check Stripe and retry the same request to reconcile",
		"Payment uncertain, so check Stripe before retrying this request.",
		"legacy link has no shop identifier: owner review required":
		return true
	}
	if !strings.HasPrefix(message, "Stripe HTTP ") {
		return false
	}
	rest := strings.TrimPrefix(message, "Stripe HTTP ")
	if len(rest) < 4 {
		return false
	}
	code, err := strconv.Atoi(rest[:3])
	if err != nil || code < 300 || code > 599 {
		return false
	}
	switch rest[3:] {
	case ". Stripe refused the request.", ". Stripe refused: the key may not create payment links.",
		". Stripe refused: the key may not perform this operation.", ". Stripe reported a conflicting request. Check again.",
		". Stripe received too many requests. Try again later.", ": unknown result: check Stripe and retry the same request to reconcile":
		return true
	}
	return false
}

const paymentLinkError = "Payment links must be HTTPS URLs without a username or password."

func validPaymentLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, "\\ \t\r\n")
}

func (s *shop) configurePayments() error {
	raw, mode := os.Getenv("STOREFRONT_PAYMENT_OPTIONS"), os.Getenv("STOREFRONT_STRIPE")
	if raw == "" && mode == "" && len(s.catalog.PaymentOptions) == 0 {
		return nil
	}
	fixture := os.Getenv("PAYMENT_FIXTURE") != ""
	if mode != "" && (mode != "test" && mode != "fixture" || (mode == "fixture") != fixture) {
		return errors.New("use STOREFRONT_STRIPE=test or a local fixture")
	}
	if os.Getenv("PAYMENT_KEY") != "" {
		return errors.New("keep the Stripe credential in the vault, outside the store")
	}
	for _, option := range s.catalog.PaymentOptions {
		if option.Link != "" && !validPaymentLink(option.Link) {
			return errors.New("catalog.json payment_options: " + paymentLinkError)
		}
	}
	p := &paymentSettings{options: s.catalog.PaymentOptions, stripe: mode, hold: 24 * time.Hour, busy: map[string]bool{}}
	if raw != "" {
		if err := runPayment("", "", &p.options, "options", raw); err != nil {
			return errors.New("Check STOREFRONT_PAYMENT_OPTIONS and register payment-options. " + paymentLinkError)
		}
	}
	if len(p.options) == 0 && mode == "" {
		return errors.New("enable at least one payment option")
	}
	if d := os.Getenv("STOREFRONT_HOLD"); d != "" {
		var e error
		p.hold, e = time.ParseDuration(d)
		if e != nil || p.hold <= 0 {
			return errors.New("STOREFRONT_HOLD must be a positive duration")
		}
	}
	s.pay = p
	return nil
}

const stripeAmountNotice = "Stripe accepts order totals from $0.50 to $999,999.99."
const testNotice = "TEST, no money received"

func (p paymentRecord) testNotice() string {
	if p.Stripe == "test" && strings.HasPrefix(p.Reference, "pi_") {
		return testNotice
	}
	return ""
}

func (s *shop) shipping() *int64 {
	if s.pay == nil || s.pay.stripe == "" {
		return nil
	}
	return s.catalog.ShippingCents
}

func (s *shop) delivery(w http.ResponseWriter, r *http.Request, receipt *pickupReceipt) (int64, bool) {
	switch r.PostForm.Get("delivery") {
	case "", "pickup":
		return 0, true
	case "shipping":
		if cents := s.shipping(); cents != nil {
			receipt.Kind, receipt.ShippingCents = "shipping", cents
			return *cents, true
		}
	}
	http.Error(w, "Choose an available delivery option.", http.StatusBadRequest)
	return 0, false
}

func (s *shop) preparePayment(w http.ResponseWriter, o *order) bool {
	if s.pay == nil {
		return true
	}
	p := &paymentRecord{Stripe: s.pay.stripe, Expires: time.Now().UTC().Add(s.pay.hold)}
	if p.Stripe != "" {
		if o.Total < 50 || o.Total > 99999999 {
			p.Unavailable = stripeAmountNotice
			if len(s.pay.options) == 0 || o.Receipt.Kind == "shipping" {
				http.Error(w, p.Unavailable, 400)
				return false
			}
		}
		if s.records.ShopID == "" {
			s.records.ShopID = newReservationID()
		}
	}
	o.Payment = p
	return true
}

func stripeSummary(lines []pickupLine) string {
	var parts []string
	for _, l := range lines {
		parts = append(parts, fmt.Sprintf("%d × %s", l.Quantity, l.Name))
	}
	summary := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, strings.Join(parts, ", "))
	if len(summary) <= 500 {
		return summary
	}
	end := 497
	for !utf8.RuneStart(summary[end]) {
		end--
	}
	return summary[:end] + "…"
}

func (s *shop) orderIndex(id string) int {
	return slices.IndexFunc(s.records.Orders, func(o order) bool { return o.Receipt != nil && o.Receipt.ID == id })
}

func browserID(nonce string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("browser:"+nonce)))
}

func requestHash(r *http.Request) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(r.PostForm.Encode())))
}

func (s *shop) stripe(o order, action, shopID string) (paymentReply, error) {
	p := o.Payment
	var reply paymentReply
	if p.Reference == "owner" {
		action = "cash"
	}
	if s.pay == nil || s.pay.stripe != p.Stripe {
		return reply, errors.New("restore original Stripe setting")
	}
	verb := "create"
	if p.Started || p.Reference != "" {
		verb = "status"
	}
	if action != "check" {
		verb = "deactivate"
	}
	err := runPayment(shopID, p.Stripe, &reply, verb, o.Receipt.ID, strconv.FormatInt(o.Total, 10), stripeSummary(o.Receipt.Lines), o.Receipt.Kind)
	if err != nil {
		return reply, err
	}
	switch reply.Status {
	case "pending":
		if verb == "create" {
			return reply, nil
		}
	case "active":
		if p.Reference == "" && verb != "deactivate" && reply.Option != nil && reply.Option.Kind == "stripe" {
			if validPaymentLink(reply.Option.Link) {
				return reply, nil
			}
		}
	case "paid", "refunded", "refund_pending":
		if strings.HasPrefix(reply.Payment, "pi_") && (p.Reference == "" || p.Reference == "owner" || p.Reference == reply.Payment) {
			return reply, nil
		}
	case "inactive":
		if p.Reference == "" || p.Reference == "owner" {
			return reply, nil
		}
	}
	return reply, errors.New("unexpected payment status")
}

// Caller holds mu. Keep the reservation in stock accounting while waiting
// for the service, but let unrelated buyers and staff use the shop.
func (s *shop) settle(id, action string) (buyerReceipt, error) {
	i := s.orderIndex(id)
	if i < 0 {
		return buyerReceipt{}, errors.New("order missing")
	}
	o := s.records.Orders[i]
	view := buyerReceipt{pickupReceipt: o.Receipt}
	if action == "relist" {
		if o.Payment == nil || o.Receipt.Status != "refunded" || o.Payment.Warning != "" || (s.pay != nil && s.pay.busy[id]) {
			return view, errors.New("Only a confirmed refund without payment warnings can be relisted.")
		}
		p := *o.Payment
		p.Relisted = true
		next := s.records
		next.Orders = slices.Clone(next.Orders)
		next.Orders[i].Payment = &p
		return view, s.save(next)
	}
	if o.Payment == nil {
		return view, nil
	}
	p, r := *o.Payment, *o.Receipt
	manualRelease := action == "release"
	if manualRelease && (r.Status != "open" || !p.CanRelease()) {
		return view, errors.New("Only a held order with a missing Stripe link can be released by hand.")
	}
	lateConfirm := r.Status == "expired" && action == "confirm"
	if !lateConfirm && r.Status != "open" && r.Status != "paid" && r.Status != "closed" && r.Status != "refunded" && r.Status != "refund_pending" {
		view.MessageForBuyer = "Order " + r.Status
		return view, nil
	}
	if action == "confirm" && (r.Kind == "shipping" || s.pay == nil || len(s.pay.options) == 0) {
		return view, errors.New("This order requires Stripe payment.")
	}
	if action != "confirm" && (s.pay == nil || s.pay.stripe != p.Stripe) {
		view.MessageForBuyer = "Payment settings changed. Contact the shop."
		return view, errors.New("restore original payment settings")
	}
	if s.pay.busy[id] && action != "confirm" {
		view.MessageForBuyer = "Checking payment. Refresh shortly."
		return view, errors.New("payment check in progress")
	}
	if r.Status == "refund_pending" && action != "check" {
		view.MessageForBuyer = "Refund pending"
		return view, nil
	}
	if (r.Status == "paid" || r.Status == "closed" || r.Status == "refunded") && (action != "check" || !p.needsStripeCheck()) {
		view.MessageForBuyer = map[string]string{"paid": "Paid", "closed": "Order closed", "refunded": "Refunded"}[r.Status]
		return view, nil
	}
	if r.Status == "open" && action != "confirm" && !manualRelease && !time.Now().Before(p.Expires) {
		action = "expired"
	}
	reply := paymentReply{Status: "inactive"}
	var err error
	if lateConfirm {
		available := map[string]int{}
		for _, item := range s.inventory() {
			available[item.ID] = item.Stock
		}
		for id, line := range o.Lines {
			if available[id] < line.Quantity {
				return view, errors.New("Reservation expired. The items are no longer available. Issue a manual refund.")
			}
		}
	}
	if p.Stripe != "" && p.Unavailable == "" && action != "confirm" {
		shopID := s.records.ShopID
		s.pay.busy[id] = true
		s.mu.Unlock()
		reply, err = s.stripe(o, action, shopID)
		s.mu.Lock()
		delete(s.pay.busy, id)
		// A different (legacy) order could have been removed during the call.
		i = s.orderIndex(id)
		if i < 0 {
			return view, errors.New("order missing")
		}
		// Cash may have been recorded while the Stripe request ran.
		// Keep that receipt and let the next check close the link.
		current := s.records.Orders[i]
		if p.Reference != "owner" && current.Payment.Reference == "owner" {
			return buyerReceipt{pickupReceipt: current.Receipt, MessageForBuyer: "Paid"}, nil
		}
		if current.Receipt.Status == "closed" {
			r.Status = "closed"
		}
		if err == nil && action == "check" && r.Status == "open" && time.Now().After(p.Expires) && reply.Payment == "" {
			return s.settle(id, "expired")
		}
	}
	if manualRelease && err != nil && err.Error() == linkAccountMismatch {
		// The owner attested that the link and any open sessions are closed
		// and that no payment was received. Keep the Stripe journal intact.
		err = nil
	}
	if (r.Status == "refund_pending" || r.Status == "refunded") && reply.Status == "paid" {
		err = errors.New("refund missing")
	}
	if p.Reference == "owner" && reply.Payment != "" && reply.Status != "refunded" {
		err = errors.New(secondPaymentWarning)
	}
	if action != "confirm" {
		p.Warning = ""
	}
	var refused createRefusal
	switch {
	case errors.As(err, &refused):
		p.Warning = refused.Error()
		p.Started = false
		view.MessageForBuyer = "Stripe could not create a payment link. Contact the shop or use another available payment option."
		if r.Kind != "shipping" {
			view.Options = slices.Clone(s.pay.options)
		}
		view.Expires = p.Expires.Format(time.RFC3339)
	case err != nil:
		p.Warning = "Payment uncertain. Check Stripe for a second payment or open link before releasing stock. Retry from Staff."
		if publicPaymentError(err.Error()) {
			p.Warning = err.Error()
		}
		if action == "check" {
			p.Started = true
		}
		view.MessageForBuyer = "Payment needs the shop’s attention."
	case p.Reference == "owner" && action == "check":
		p.Started = false
		view.MessageForBuyer = "Paid"
	case reply.Status == "paid" || reply.Status == "refunded" || reply.Status == "refund_pending":
		p.Reference = reply.Payment
		if r.Status != "closed" || reply.Status != "paid" {
			r.Status = reply.Status
		}
		view.MessageForBuyer = map[string]string{"paid": "Paid", "refunded": "Refunded", "refund_pending": "Refund pending"}[reply.Status]
	case action == "confirm":
		if p.Stripe != "" && (p.Started || s.pay.busy[id]) {
			p.Started = true
			if p.Warning == "" {
				p.Warning = "Cash recorded. Check Stripe to close any open payment link."
			}
		}
		r.Status = "paid"
		p.Reference = "owner"
		view.MessageForBuyer = "Paid"
	case action == "cancel" || manualRelease:
		r.Status = "cancelled"
		view.MessageForBuyer = "Reservation cancelled"
	case action == "expired":
		r.Status = "expired"
		view.MessageForBuyer = "Reservation expired"
	default:
		p.Started = reply.Status == "active"
		view.MessageForBuyer = p.Unavailable
		if r.Kind != "shipping" {
			view.Options = slices.Clone(s.pay.options)
		}
		view.Expires = p.Expires.Format(time.RFC3339)
		if reply.Status == "active" {
			view.Options = append(view.Options, *reply.Option)
		}
		if reply.Status == "pending" {
			view.MessageForBuyer = "Waiting for the owner to approve Pay now. Refresh after approval."
		}
	}
	r.TestNotice = p.testNotice()
	if p != *o.Payment || r.Status != o.Receipt.Status || r.TestNotice != o.Receipt.TestNotice {
		next := s.records
		next.Orders = slices.Clone(next.Orders)
		next.Orders[i].Payment = &p
		next.Orders[i].Receipt = &r
		if e := s.save(next); e != nil {
			log.Print("Payment update could not be saved. Check the shop data directory and Stripe.")
			return buyerReceipt{pickupReceipt: o.Receipt, MessageForBuyer: "Contact the shop before paying."}, e
		}
	}
	view.pickupReceipt = &r
	return view, err
}

func (s *shop) buyerJSON(w http.ResponseWriter, code int, r *pickupReceipt) {
	view, _ := s.settle(r.ID, "check")
	pickupJSON(w, code, view)
}

func (s *shop) ordered(w http.ResponseWriter, id, nonce string) {
	view, _ := s.settle(id, "check")
	if nonce != "" {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
	}
	render(w, "ordered", struct {
		buyerReceipt
		Payment, Place, Nonce string
		Hours                 map[string]string
	}{view, payment(), s.catalog.PickupPlace, nonce, s.catalog.Hours})
}

func (s *shop) ownerPayment(w http.ResponseWriter, r *http.Request) {
	if !s.staffAuthorized(w, r, 'u') {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.ParseForm() != nil || !hmac.Equal([]byte(r.PostForm.Get("token")), []byte(s.pickupCloseToken())) {
		http.Error(w, "Current staff form required.", 403)
		return
	}
	action := r.PostForm.Get("action")
	if s.callerOf(r).Facet != "owner" && (action != "confirm" || !s.pay.offersCash()) {
		http.Error(w, "Only the owner can take this payment action.", 403)
		return
	}
	if action != "check" && action != "confirm" && action != "cancel" && action != "release" && action != "relist" {
		http.Error(w, "Choose a payment action.", 400)
		return
	}
	if action == "release" && r.PostForm.Get("closed_unpaid") != "yes" {
		http.Error(w, "Confirm that the Stripe link and its open sessions are closed and no payment was received.", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, e := s.settle(r.PostForm.Get("id"), action)
	if e != nil {
		http.Error(w, e.Error(), 409)
		return
	}
	if action == "confirm" && v.Status != "paid" || (action == "cancel" || action == "release") && v.Status != "cancelled" && v.Status != "expired" {
		http.Error(w, "Order is "+v.Status+". Review the payment on Staff.", 409)
		return
	}
	w.Header().Set("Location", "../../staff")
	w.WriteHeader(303)
}

func (p paymentRecord) needsStripeCheck() bool {
	return p.Stripe != "" && p.Unavailable == "" && (p.Started || strings.HasPrefix(p.Reference, "pi_"))
}

func (s *shop) sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for _, o := range s.records.Orders {
		if o.Payment != nil && (o.Receipt.Status == "open" && !time.Now().Before(o.Payment.Expires) || o.Payment.needsStripeCheck()) {
			ids = append(ids, o.Receipt.ID)
		}
	}
	for _, id := range ids {
		if _, e := s.settle(id, "check"); e != nil {
			log.Print("Review payment warnings on Staff.")
		}
	}
}

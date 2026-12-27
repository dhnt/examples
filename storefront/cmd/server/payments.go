package main

import (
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

type paymentRecord struct {
	Stripe    string `json:",omitempty"`
	Expires   time.Time
	Reference string `json:",omitempty"`
	Warning   string `json:",omitempty"`
	Started   bool   `json:",omitempty"`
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

func runPayment(mode string, out any, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	argv := []string{"payment-options"}
	if mode == "test" {
		argv = []string{"secret", "exec", "payment-options/stripe=PAYMENT_KEY", "--", "bashy", "payment-options"}
	}
	c := exec.CommandContext(ctx, "bashy", append(argv, args...)...)
	c.WaitDelay = time.Second
	b, e := c.Output()
	if e != nil || json.Unmarshal(b, out) != nil {
		return errors.New("payment-options failed")
	}
	return nil
}

func (s *shop) configurePayments() error {
	raw, mode := os.Getenv("STOREFRONT_PAYMENT_OPTIONS"), os.Getenv("STOREFRONT_STRIPE")
	if raw == "" && mode == "" {
		return nil
	}
	fixture := os.Getenv("PAYMENT_FIXTURE") != ""
	if mode != "" && (mode != "test" && mode != "fixture" || (mode == "fixture") != fixture) {
		return errors.New("use STOREFRONT_STRIPE=test or a local fixture")
	}
	if os.Getenv("PAYMENT_KEY") != "" {
		return errors.New("keep the Stripe credential in the vault, outside the store")
	}
	p := &paymentSettings{stripe: mode, hold: 24 * time.Hour, busy: map[string]bool{}}
	if raw != "" {
		if err := runPayment("", &p.options, "options", raw); err != nil {
			return errors.New("check STOREFRONT_PAYMENT_OPTIONS and register payment-options")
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

func (s *shop) attachPayment(o *order) {
	if s.pay != nil {
		o.Payment = &paymentRecord{Stripe: s.pay.stripe, Expires: time.Now().UTC().Add(s.pay.hold)}
	}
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

func (s *shop) stripe(o order, action string) (paymentReply, error) {
	p := o.Payment
	var reply paymentReply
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
	var lines []string
	for _, l := range o.Receipt.Lines {
		lines = append(lines, fmt.Sprintf("%d × %s", l.Quantity, l.Name))
	}
	err := runPayment(p.Stripe, &reply, verb, o.Receipt.ID, strconv.FormatInt(o.Total, 10), strings.Join(lines, ", "), "pickup")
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
			u, e := url.Parse(reply.Option.Link)
			if e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil {
				return reply, nil
			}
		}
	case "paid", "refunded", "refund_pending":
		if strings.HasPrefix(reply.Payment, "pi_") && (p.Reference == "" || p.Reference == reply.Payment) {
			return reply, nil
		}
	case "inactive":
		if verb == "deactivate" {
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
	if o.Payment == nil {
		return view, nil
	}
	p, r := *o.Payment, *o.Receipt
	if r.Status != "open" && r.Status != "paid" && r.Status != "refund_pending" {
		view.MessageForBuyer = "Order " + r.Status
		return view, nil
	}
	if s.pay == nil || s.pay.stripe != p.Stripe {
		view.MessageForBuyer = "Payment settings changed. Contact the shop."
		return view, errors.New("restore original payment settings")
	}
	if s.pay.busy[id] {
		view.MessageForBuyer = "Checking payment. Refresh shortly."
		return view, errors.New("payment check in progress")
	}
	if r.Status == "refund_pending" && action != "check" {
		view.MessageForBuyer = "Refund pending"
		return view, nil
	}
	if r.Status == "paid" && (action != "check" || p.Reference == "owner") {
		view.MessageForBuyer = "Paid"
		return view, nil
	}
	if r.Status == "open" && !time.Now().Before(p.Expires) {
		action = "expired"
	}
	reply := paymentReply{Status: "inactive"}
	var err error
	if p.Stripe != "" {
		s.pay.busy[id] = true
		s.mu.Unlock()
		reply, err = s.stripe(o, action)
		s.mu.Lock()
		delete(s.pay.busy, id)
		// A different (legacy) order could have been removed during the call.
		i = s.orderIndex(id)
		if i < 0 {
			return view, errors.New("order missing")
		}
		if err == nil && action == "check" && r.Status == "open" && time.Now().After(p.Expires) && reply.Payment == "" {
			return s.settle(id, "expired")
		}
	}
	if r.Status == "refund_pending" && reply.Status == "paid" {
		err = errors.New("refund missing")
	}
	p.Warning = ""
	switch {
	case err != nil:
		p.Warning = "Payment uncertain. Check Stripe for a second payment or open link before releasing stock. Retry from Staff."
		view.MessageForBuyer = "Payment needs the shop’s attention."
	case reply.Status == "paid" || reply.Status == "refunded" || reply.Status == "refund_pending":
		p.Reference = reply.Payment
		r.Status = reply.Status
		view.MessageForBuyer = map[string]string{"paid": "Paid", "refunded": "Refunded", "refund_pending": "Refund pending"}[r.Status]
	case action == "confirm":
		r.Status = "paid"
		p.Reference = "owner"
		view.MessageForBuyer = "Paid"
	case action == "cancel" || action == "expired":
		r.Status = action
		if action == "cancel" {
			r.Status = "cancelled"
		}
		view.MessageForBuyer = "Reservation " + r.Status
	default:
		view.Options = slices.Clone(s.pay.options)
		view.Expires = p.Expires.Format(time.RFC3339)
		if reply.Status == "active" {
			p.Started = true
			view.Options = append(view.Options, *reply.Option)
		}
		if reply.Status == "pending" {
			view.MessageForBuyer = "Waiting for the owner to approve Pay now. Refresh after approval."
		}
	}
	if p != *o.Payment || r.Status != o.Receipt.Status {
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
	if s.callerOf(r).Facet != "owner" || r.ParseForm() != nil || !hmac.Equal([]byte(r.PostForm.Get("token")), []byte(s.pickupCloseToken())) {
		http.Error(w, "Owner sign-in and current staff form required.", 403)
		return
	}
	action := r.PostForm.Get("action")
	if action != "check" && action != "confirm" && action != "cancel" {
		http.Error(w, "Choose a payment action.", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, e := s.settle(r.PostForm.Get("id"), action)
	if e != nil || action == "confirm" && v.Status != "paid" || action == "cancel" && v.Status != "cancelled" && v.Status != "expired" {
		http.Error(w, "Stock retained. Check the payment and link in Stripe and reload Staff.", 409)
		return
	}
	w.Header().Set("Location", "../../staff")
	w.WriteHeader(303)
}

func (s *shop) sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for _, o := range s.records.Orders {
		if o.Payment != nil && (o.Receipt.Status == "refund_pending" || o.Receipt.Status == "open" && (!time.Now().Before(o.Payment.Expires) || o.Payment.Started)) {
			ids = append(ids, o.Receipt.ID)
		}
	}
	for _, id := range ids {
		if _, e := s.settle(id, "check"); e != nil {
			log.Print("Reservation held. Review payments on Staff.")
		}
	}
}

package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed catalog.json facets.json pages.html all:photos
var assets embed.FS

type item struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Photo     string `json:"photo,omitempty"`
	Condition string `json:"condition,omitempty"`
	Price     int64  `json:"price_cents"`
	Stock     int    `json:"stock"`
}

type catalog struct {
	ShippingCents  *int64          `json:"shipping_cents,omitempty"`
	Name           string          `json:"name,omitempty"`
	GarageSale     bool            `json:"garage_sale,omitempty"`
	PaymentOptions []paymentOption `json:"payment_options,omitempty"`
	Items          []item
	Hours          map[string]string
	BookingsPerDay int    `json:"bookings_per_day"`
	PickupPlace    string `json:"pickup_place"`
}

type line struct {
	Name     string
	Quantity int
	Price    int64
}

type order struct {
	Browser       bool           `json:",omitempty"`
	Payment       *paymentRecord `json:",omitempty"`
	Name, Contact string
	Lines         map[string]line
	Total         int64
	Receipt       *pickupReceipt `json:",omitempty"`
	RequestHash   string         `json:",omitempty"`
}

type booking struct {
	Name, Contact, Date string
}

type records struct {
	ShopID   string `json:",omitempty"`
	Orders   []order
	Bookings []booking
}

type shop struct {
	photos    map[string][]byte
	pay       *paymentSettings
	catalog   catalog
	blueprint blueprint
	formKey   []byte
	file      string
	passcode  string
	mu        sync.Mutex
	records   records
}

type openDay struct{ Day, Hours string }

// week lists the open days from Monday to Sunday.
func week(hours map[string]string) []openDay {
	var days []openDay
	for i := range 7 {
		day := time.Weekday((i + 1) % 7).String()
		if h := hours[day]; h != "" {
			days = append(days, openDay{day, h})
		}
	}
	return days
}

func money(cents int64) string { return fmt.Sprintf("$%d.%02d", cents/100, cents%100) }

var pages = template.Must(template.New("pages.html").Funcs(template.FuncMap{
	"money":         money,
	"shippingMoney": func(cents *int64) string { return money(*cents) },
	"week":          week,
}).ParseFS(assets, "pages.html"))

func openShop(source fs.FS, data, passcode string) (*shop, error) {
	s := &shop{file: filepath.Join(data, "storefront.json"), passcode: passcode}
	raw, err := fs.ReadFile(source, "catalog.json")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.catalog); err != nil {
		return nil, err
	}
	if s.catalog.ShippingCents != nil && (*s.catalog.ShippingCents < 0 || *s.catalog.ShippingCents > 99999999) {
		return nil, errors.New("Use a shipping charge from 0 to 99999999 cents.")
	}
	if err := s.configurePayments(); err != nil {
		return nil, err
	}
	if err := s.loadPhotos(source); err != nil {
		return nil, err
	}
	if s.blueprint, err = loadBlueprint(source); err != nil {
		return nil, err
	}
	s.formKey = []byte(passcode)
	if passcode == "" {
		s.formKey = make([]byte, 32)
		if _, err := rand.Read(s.formKey); err != nil {
			return nil, err
		}
	}
	raw, err = os.ReadFile(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.records); err != nil {
		return nil, err
	}
	migrated := false
	for _, o := range s.records.Orders {
		if o.Payment != nil && o.Payment.Stripe != "" {
			if s.records.ShopID == "" {
				s.records.ShopID = newReservationID()
				migrated = true
			}
			if notice := o.Payment.testNotice(); o.Receipt.TestNotice != notice {
				o.Receipt.TestNotice = notice
				migrated = true
			}
			if (o.Total < 50 || o.Total > 99999999) && o.Payment.Unavailable == "" {
				o.Payment.Unavailable = stripeAmountNotice
				migrated = true
			}
		}
		if o.Payment != nil && (o.Receipt.Status == "open" || o.Receipt.Status == "refund_pending") && (s.pay == nil || s.pay.stripe != o.Payment.Stripe) {
			o.Payment.Warning = "Restore the original payment settings. Reservation held and any Stripe link may still take payment."
			log.Print(o.Payment.Warning)
		}
	}
	if migrated {
		if err := s.save(s.records); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// save publishes the replacement only after it reaches the data directory.
func (s *shop) save(next records) error {
	if err := os.MkdirAll(filepath.Dir(s.file), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.file), ".storefront-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	writeErr := json.NewEncoder(f).Encode(next)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), s.file); err != nil {
		return err
	}
	s.records = next
	return nil
}

func (s *shop) inventory() []item {
	items := append([]item(nil), s.catalog.Items...)
	for i := range items {
		for _, order := range s.records.Orders {
			if order.Payment != nil && (order.Receipt.Status == "cancelled" || order.Receipt.Status == "expired" || order.Payment.Relisted) {
				continue
			}
			items[i].Stock -= order.Lines[items[i].ID].Quantity
		}
		items[i].Stock = max(0, items[i].Stock)
	}
	return items
}

func (s *shop) title() string {
	if s.catalog.Name != "" {
		return s.catalog.Name
	}
	if s.catalog.GarageSale {
		return "Garage sale"
	}
	return "Storefront"
}

func (s *shop) receiptTitle() string {
	if s.catalog.GarageSale || s.catalog.Name != "" {
		return s.title()
	}
	return ""
}

func (s *shop) loadPhotos(source fs.FS) error {
	s.photos = make(map[string][]byte)
	for i, item := range s.catalog.Items {
		if item.Photo == "" {
			continue
		}
		if item.Photo != filepath.Base(item.Photo) || strings.ContainsAny(item.Photo, "/\\") {
			return errors.New("Use a photo filename without a folder.")
		}
		f, err := source.Open("photos/" + item.Photo)
		if err != nil {
			return err
		}
		data, err := cleanPhoto(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("Photo for %s: %w", item.Name, err)
		}
		name := strconv.Itoa(i) + ".jpg"
		s.photos[name] = data
		s.catalog.Items[i].Photo = "photos/" + name
	}
	return nil
}

func cleanPhoto(f fs.File) ([]byte, error) {
	const maxPhoto = 32 << 20
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxPhoto {
		return nil, errors.New("Choose a JPEG or PNG up to 32 MB.")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxPhoto+1))
	if err != nil || len(data) > maxPhoto {
		return nil, errors.New("Could not read photo.")
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > 24_000_000 {
		return nil, errors.New("Choose a JPEG or PNG up to 24 megapixels.")
	}
	pixels, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var clean bytes.Buffer
	pixels = upright(pixels, orientation(data, kind))
	err = jpeg.Encode(&clean, resizePhoto(pixels), &jpeg.Options{Quality: 85})
	return clean.Bytes(), err
}

func (s *shop) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /photos/{name}", func(w http.ResponseWriter, r *http.Request) {
		data, ok := s.photos[r.PathValue("name")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(data)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		chosen := chosenOptions(r)
		items, err := s.applyOptions(s.inventory(), chosen)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		type option struct {
			visitorOption
			Chosen bool
		}
		var options []option
		for _, o := range s.blueprint.Options {
			options = append(options, option{o, slices.Contains(chosen, o.ID)})
		}
		nonce := ""
		if s.pay != nil {
			nonce = newReservationID()
			w.Header().Set("Cache-Control", "no-store")
		}
		render(w, "catalog", struct {
			Title       string
			Reservation string
			Shipping    *int64
			Items       []item
			Hours       map[string]string
			Options     []option
		}{s.title(), nonce, s.shipping(), items, s.catalog.Hours, options})
	})
	mux.HandleFunc("POST /order", s.placeOrder)
	mux.HandleFunc("GET /catalog.json", s.publicCatalog)
	mux.HandleFunc("GET /today.json", s.today)
	mux.HandleFunc("GET /book", func(w http.ResponseWriter, r *http.Request) {
		render(w, "book", struct {
			Title string
			Hours map[string]string
		}{s.title(), s.catalog.Hours})
	})
	mux.HandleFunc("POST /book", s.book)
	mux.HandleFunc("GET /staff", s.staff)
	if s.pay != nil {
		mux.HandleFunc("POST /staff/orders/payment", s.ownerPayment)
	}
	mux.HandleFunc("POST /staff/orders/close", s.closePickup)
	mux.HandleFunc("GET /staff/api/records", s.staffRecords)
	mux.HandleFunc("POST /staff/api/orders/close", s.closePickupAPI)
	// The records API; POST /api/orders and /api/bookings are also the
	// public order and booking contracts (form bodies, as bashy apps order
	// sends them).
	mux.HandleFunc("GET /api/{kind}", s.listAPI)
	mux.HandleFunc("POST /api/{kind}", s.createAPI)
	mux.HandleFunc("PATCH /api/{kind}/{id}", s.updateAPI)
	mux.HandleFunc("DELETE /api/{kind}/{id}", s.deleteAPI)
	mux.HandleFunc("GET /llms.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "# %s\n\nCatalog, opening hours and pickup orders at /. Book a visit at /book. Agents can read /catalog.json for terms, stock, hours and the reservation and booking tools.\n", s.title())
	})
	return mux
}

func render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pages.ExecuteTemplate(w, name, data); err != nil {
		log.Print(err)
	}
}

func contact(w http.ResponseWriter, r *http.Request) (name, contact string) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if r.ParseForm() == nil {
		name = strings.TrimSpace(r.PostForm.Get("name"))
		contact = strings.TrimSpace(r.PostForm.Get("contact"))
	}
	if name == "" || contact == "" {
		http.Error(w, "Enter a name and contact information.", http.StatusBadRequest)
		return "", ""
	}
	return name, contact
}

func (s *shop) placeOrder(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.allow(w, r, "orders", 'c'); !ok {
		return
	}
	nonce := ""
	if s.pay != nil {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if r.ParseForm() != nil || !reservationID.MatchString(r.PostForm.Get("reservation")) {
			http.Error(w, "Reload the catalog before ordering.", 400)
			return
		}
		nonce = r.PostForm.Get("reservation")
		if r.PostForm.Get("refresh") == "1" {
			s.mu.Lock()
			defer s.mu.Unlock()
			id := browserID(nonce)
			if i := s.orderIndex(id); i < 0 || !s.records.Orders[i].Browser {
				http.Error(w, "Reservation not found.", 404)
				return
			}
			s.ordered(w, id, nonce)
			return
		}
	}
	name, contact := contact(w, r)
	if name == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pay == nil && r.PostForm.Has("reservation") {
		http.Error(w, "Payment settings changed. Contact the shop before ordering again.", http.StatusConflict)
		return
	}
	// Browser orders get a receipt too, so staff can close them from /staff
	// or with bashy storefront close.
	receipt := &pickupReceipt{
		Shop: s.receiptTitle(), Schema: "dhnt.order/v1", ID: newReservationID(), Kind: "pickup", Status: "open", Currency: "USD",
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	order := order{Name: name, Contact: contact, Lines: make(map[string]line), Receipt: receipt}
	if nonce != "" {
		receipt.ID = browserID(nonce)
		order.Browser = true
		order.RequestHash = requestHash(r)
		if i := s.orderIndex(receipt.ID); i >= 0 {
			existing := s.records.Orders[i]
			if !existing.Browser || existing.RequestHash != order.RequestHash {
				http.Error(w, "Order changed. Reload the catalog.", 409)
				return
			}
			s.ordered(w, receipt.ID, nonce)
			return
		}
	}
	for _, item := range s.inventory() {
		raw := r.PostForm.Get("qty_" + item.ID)
		if raw == "" || raw == "0" {
			continue
		}
		quantity, err := strconv.Atoi(raw)
		if err == nil && quantity > 0 && item.Stock == 0 {
			http.Error(w, item.Name+" was just taken. Go back to see what is left.", http.StatusConflict)
			return
		}
		if err != nil || quantity < 1 || quantity > item.Stock {
			http.Error(w, "Check the quantity available for "+item.Name+".", http.StatusBadRequest)
			return
		}
		order.Lines[item.ID] = line{item.Name, quantity, item.Price}
		receipt.Lines = append(receipt.Lines, pickupLine{item.ID, item.Name, quantity, item.Price})
		order.Total += int64(quantity) * item.Price
	}
	if len(order.Lines) == 0 {
		http.Error(w, "Add an item to your basket.", http.StatusBadRequest)
		return
	}
	charge, ok := s.delivery(w, r, receipt)
	if !ok {
		return
	}
	order.Total += charge
	receipt.Total = order.Total
	if nonce != "" && !s.preparePayment(w, &order) {
		return
	}
	next := s.records
	next.Orders = append(next.Orders, order)
	if err := s.save(next); err != nil {
		log.Print(err)
		http.Error(w, "Could not save your request.", http.StatusInternalServerError)
		return
	}
	s.ordered(w, receipt.ID, nonce)
}

func (s *shop) book(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.allow(w, r, "bookings", 'c'); !ok {
		return
	}
	name, contact := contact(w, r)
	if name == "" {
		return
	}
	status, message := s.addBooking(name, contact, r.PostForm.Get("date"), false)
	if status != http.StatusOK {
		http.Error(w, message, status)
		return
	}
	render(w, "confirmation", message)
}

// bookAPI is the agent and CLI route to book a visit. Booking the same day
// again with the same contact returns the existing booking.
func (s *shop) bookAPI(w http.ResponseWriter, r *http.Request) {
	name, contact := contact(w, r)
	if name == "" {
		return
	}
	date := r.PostForm.Get("date")
	status, message := s.addBooking(name, contact, date, true)
	if status != http.StatusOK {
		pickupJSON(w, status, map[string]string{"date": date, "message": message})
		return
	}
	pickupJSON(w, status, bookingReceipt(contact, date, message))
}

// bookingReceipt is the visitor's dhnt.order/v1 receipt for a visit. The id
// comes from the contact and the day, so a retry returns the same receipt.
func bookingReceipt(contact, date, message string) pickupReceipt {
	return pickupReceipt{
		Schema: "dhnt.order/v1", ID: bookingID(contact, date), Kind: "booking", Status: "open",
		CreatedAt: time.Now().UTC().Format(time.RFC3339), Slot: date, Lines: []pickupLine{},
		Currency: "USD", Message: message,
	}
}

// addBooking books a visit. With retrySafe, a booking for the same day and
// contact is returned instead of a second one (agents retry); the browser
// form keeps booking as many visits as the day allows.
func (s *shop) addBooking(name, contact, date string, retrySafe bool) (int, string) {
	day, err := time.Parse(time.DateOnly, date)
	today := time.Now().Format(time.DateOnly)
	if err != nil || date < today || s.catalog.Hours[day.Weekday().String()] == "" {
		return http.StatusBadRequest, "Choose an upcoming day when the shop is open (YYYY-MM-DD). The hours are in /catalog.json."
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, booking := range s.records.Bookings {
		if booking.Date != date {
			continue
		}
		if retrySafe && strings.EqualFold(booking.Contact, contact) {
			return http.StatusOK, "Visit booked for " + date + "."
		}
		count++
	}
	if count >= s.catalog.BookingsPerDay {
		return http.StatusConflict, "This day is fully booked. Choose another day."
	}
	next := s.records
	next.Bookings = append(append([]booking(nil), next.Bookings...), booking{name, contact, date})
	if err := s.save(next); err != nil {
		log.Print(err)
		return http.StatusInternalServerError, "Could not save the booking. Try again."
	}
	return http.StatusOK, "Visit booked for " + date + "."
}

// staffAuthorized admits the staff view and its routes for op on orders:
// whoever the blueprint lets (the owner, and an active facet the owner
// granted it). Standalone, the staff passcode makes the owner; without a
// passcode it says how to enable the view.
func (s *shop) staffAuthorized(w http.ResponseWriter, r *http.Request, op byte) bool {
	w.Header().Set("Cache-Control", "no-store")
	if !underConsole() && s.passcode == "" {
		http.Error(w, "Set STOREFRONT_STAFF_PASSCODE before starting the server to enable the staff view, or run the storefront in the bashy console (bashy storefront install).", http.StatusServiceUnavailable)
		return false
	}
	if res := s.blueprint.resolve(s.callerOf(r)); !res.can("orders", op) && !underConsole() {
		w.Header().Set("WWW-Authenticate", `Basic realm="Storefront staff"`)
		http.Error(w, "Staff sign-in required: user staff, password STOREFRONT_STAFF_PASSCODE (bashy storefront --passcode-stdin).", http.StatusUnauthorized)
		return false
	}
	_, ok := s.allow(w, r, "orders", op)
	return ok
}

func (s *shop) staff(w http.ResponseWriter, r *http.Request) {
	if !s.staffAuthorized(w, r, 'r') {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	caller := s.callerOf(r)
	owner := caller.Facet == "owner"
	manual := s.pay != nil && (s.pay.offersCash() || owner && len(s.pay.options) > 0)
	manual = manual && s.blueprint.resolve(caller).can("orders", 'u')
	render(w, "staff", struct {
		records
		Owner, Manual bool
		CloseToken    string
		Title         string
	}{s.records, owner, manual, s.pickupCloseToken(), s.title()})
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8090", "listen address")
	data := flag.String("data", ".storefront", "directory for orders and bookings")
	dir := flag.String("dir", "", "storefront source directory for site MCP")
	preview := flag.Bool("preview", false, "read-only preview that reloads the source on each request")
	previewFD := flag.Uint("preview-fd", 0, "inherited preview listener")
	previewTemp := flag.String("preview-temp", "", "temporary preview directory to remove on exit")
	flag.Parse()
	var source fs.FS = assets
	if *dir != "" {
		root, err := os.OpenRoot(filepath.Join(*dir, "cmd", "server"))
		if err != nil {
			log.Fatal(err)
		}
		defer root.Close()
		source = root.FS()
	}
	s, err := openShop(source, *data, os.Getenv("STOREFRONT_STAFF_PASSCODE"))
	if err != nil {
		_ = json.NewEncoder(os.Stderr).Encode(map[string]string{"error": err.Error()})
		os.Exit(1)
	}
	if s.pay != nil {
		go func() {
			for {
				s.sweep()
				time.Sleep(min(time.Minute, max(time.Second, s.pay.hold/4)))
			}
		}()
	}
	handler := s.handler()
	if *preview {
		if *dir == "" || !strings.HasPrefix(*addr, "127.0.0.1:") {
			log.Fatal("preview requires a source directory and a loopback address")
		}
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "Preview is read-only.", http.StatusMethodNotAllowed)
				return
			}
			current, err := openShop(source, *data, os.Getenv("STOREFRONT_STAFF_PASSCODE"))
			if err != nil {
				http.Error(w, "Could not load the shop preview.", http.StatusInternalServerError)
				return
			}
			current.handler().ServeHTTP(w, r)
		})
	}
	server := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	if *preview && *previewFD != 0 {
		listener, err := net.FileListener(os.NewFile(uintptr(*previewFD), "preview-listener"))
		if err != nil {
			log.Fatal(err)
		}
		if *previewTemp != "" {
			defer os.RemoveAll(*previewTemp)
		}
		time.AfterFunc(8*time.Hour, func() { _ = server.Close() })
		_ = server.Serve(listener)
		return
	}
	log.Fatal(server.ListenAndServe())
}

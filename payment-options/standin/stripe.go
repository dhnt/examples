// Package standin provides the local, stateful Stripe subset in CONTRACT.md.
package standin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

type row map[string]any
type Stripe struct {
	sync.Mutex
	links, sessions, refunds []row
	prices                   map[string]int
	shipping                 map[string]bool
	replies                  map[string]row
	params                   map[string]string
	refundRefusals           map[string]int
	// Fault switches. Change under Lock when a request can be in flight.
	Timeout, Lose, Refuse         string
	Duplicate, Second, WrongTotal bool
	Writes, Reads                 int
	RefusalCode                   int
	Live, HideLinks               bool
}

func (s *Stripe) Counts() (int, int) { s.Lock(); defer s.Unlock(); return len(s.links), len(s.refunds) }
func (s *Stripe) Evict() {
	s.Lock()
	defer s.Unlock()
	s.replies = nil
	s.params = nil
	s.refundRefusals = nil
}
func (s *Stripe) link(id string) row {
	for _, v := range s.links {
		if v["id"] == id {
			return v
		}
	}
	return nil
}

// Checkout models the hosted form. No buyer address is stored.
func (s *Stripe) Checkout(id string, address bool) string {
	s.Lock()
	defer s.Unlock()
	l := s.link(id)
	if l == nil || l["active"] != true {
		return "Sold"
	}
	if s.shipping[id] != address {
		return "address mismatch"
	}
	l["active"] = false
	pi := fmt.Sprintf("pi_%d", len(s.sessions)+1)
	s.sessions = append(s.sessions, row{"livemode": s.Live, "id": fmt.Sprintf("cs_%d", len(s.sessions)+1), "payment_link": id, "payment_intent": pi, "amount_total": s.prices[id], "currency": "usd", "status": "complete", "payment_status": "paid"})
	return pi
}

// CloseLink models an owner closing the link in their Stripe dashboard.
func (s *Stripe) CloseLink(id string) {
	s.Lock()
	defer s.Unlock()
	s.link(id)["active"] = false
}
func (s *Stripe) Open(id string) {
	s.Lock()
	defer s.Unlock()
	s.sessions = append(s.sessions, row{"livemode": s.Live, "id": fmt.Sprintf("cs_%d", len(s.sessions)+1), "payment_link": id, "status": "open", "payment_status": "unpaid"})
}
func (s *Stripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	user, pw, ok := r.BasicAuth()
	if !ok || user != "stand-in" || pw != "" {
		w.WriteHeader(401)
		return
	}
	if r.Header.Get("Stripe-Version") != "2026-12-16.endive" {
		w.WriteHeader(400)
		return
	}
	path := r.URL.Path
	if r.Method == "GET" {
		s.Reads++
		q := r.URL.Query()
		rows := []row{}
		if strings.HasPrefix(path, "/v1/payment_links/") && q.Get("expand[]") == "line_items" {
			id := strings.TrimPrefix(path, "/v1/payment_links/")
			l := s.link(id)
			if l == nil {
				w.WriteHeader(404)
				return
			}
			data := row{}
			for k, v := range l {
				data[k] = v
			}
			data["line_items"] = row{"data": []row{{"amount_total": s.prices[id], "currency": "usd", "quantity": 1}}, "has_more": false}
			data["restrictions"] = row{"completed_sessions": row{"limit": 1}}
			if s.shipping[id] {
				data["shipping_address_collection"] = row{"allowed_countries": []string{"US"}}
			}
			json.NewEncoder(w).Encode(data)
			return
		}
		switch path {
		case "/v1/payment_links":
			if !s.HideLinks {
				rows = append(rows, s.links...)
			}
		case "/v1/checkout/sessions":
			if s.link(q.Get("payment_link")) == nil {
				w.WriteHeader(400)
				return
			}
			for _, v := range s.sessions {
				if v["payment_link"] == q.Get("payment_link") {
					rows = append(rows, v)
					if v["payment_status"] == "paid" {
						if s.Duplicate {
							rows = append(rows, v)
						}
						if s.Second || s.WrongTotal {
							other := row{}
							for k, x := range v {
								other[k] = x
							}
							other["id"] = "cs_extra"
							other["payment_intent"] = "pi_extra"
							if s.WrongTotal {
								other["amount_total"] = 1
							}
							rows = append(rows, other)
						}
					}
				}
			}
		case "/v1/refunds":
			for _, v := range s.refunds {
				if v["payment_intent"] == q.Get("payment_intent") {
					rows = append(rows, v)
				}
			}
		default:
			w.WriteHeader(404)
			return
		}
		if after := q.Get("starting_after"); after != "" {
			for len(rows) > 0 {
				first := rows[0]
				rows = rows[1:]
				if first["id"] == after {
					break
				}
			}
		}
		more := len(rows) > 2
		if more {
			rows = rows[:2]
		}
		json.NewEncoder(w).Encode(row{"data": rows, "has_more": more})
		return
	}
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.ParseForm() != nil {
		w.WriteHeader(400)
		return
	}
	s.Writes++
	key := r.Header.Get("Idempotency-Key")
	f := r.PostForm
	if key == "" || len(key) > 255 {
		w.WriteHeader(400)
		return
	}
	if s.replies == nil {
		s.replies = map[string]row{}
		s.params = map[string]string{}
	}
	if answer := s.replies[key]; answer != nil {
		if s.params[key] != path+f.Encode() {
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(answer)
		return
	}
	if code := s.refundRefusals[key]; code != 0 {
		if s.params[key] != path+f.Encode() {
			code = 400
		}
		w.WriteHeader(code)
		return
	}
	if s.Refuse == path {
		code := s.RefusalCode
		if code == 0 {
			code = 400
		}
		if path == "/v1/refunds" {
			if s.refundRefusals == nil {
				s.refundRefusals = map[string]int{}
			}
			s.refundRefusals[key] = code
			s.params[key] = path + f.Encode()
		}
		w.WriteHeader(code)
		return
	}
	answer := s.write(path, f)
	if answer == nil {
		w.WriteHeader(400)
		return
	}
	s.replies[key] = answer
	s.params[key] = path + f.Encode()
	if s.Timeout == path {
		s.Timeout = ""
		<-r.Context().Done()
		return
	}
	if s.Lose == path {
		s.Lose = ""
		panic(http.ErrAbortHandler)
	}
	json.NewEncoder(w).Encode(answer)
}
func (s *Stripe) write(path string, f url.Values) row {
	switch {
	case path == "/v1/payment_links":
		amount, e := strconv.Atoi(f.Get("line_items[0][price_data][unit_amount]"))
		const country = "shipping_address_collection[allowed_countries][0]"
		ship := f.Has(country)
		fields := 9
		if ship {
			fields++
			if f.Get(country) != "US" {
				return nil
			}
		}
		if f.Get("metadata[shop]") == "" || e != nil || amount < 50 || amount > 99999999 || len(f) != fields || f.Get("line_items[0][quantity]") != "1" || f.Get("line_items[0][price_data][currency]") != "usd" || strings.TrimSpace(f.Get("line_items[0][price_data][product_data][name]")) == "" || f.Get("restrictions[completed_sessions][limit]") != "1" || f.Get("inactive_message") != "Sold" || f.Get("metadata[reservation]") == "" || f.Get("metadata[request]") == "" {
			return nil
		}
		if s.prices == nil {
			s.prices = map[string]int{}
			s.shipping = map[string]bool{}
		}
		id := fmt.Sprintf("plink_%d", len(s.links)+1)
		s.prices[id] = amount
		s.shipping[id] = ship
		l := row{"livemode": s.Live, "id": id, "url": "https://checkout.invalid/" + id, "active": true, "metadata": row{"shop": f.Get("metadata[shop]"), "reservation": f.Get("metadata[reservation]"), "request": f.Get("metadata[request]")}}
		s.links = append(s.links, l)
		return l
	case strings.HasPrefix(path, "/v1/payment_links/"):
		l := s.link(strings.TrimPrefix(path, "/v1/payment_links/"))
		if l == nil || len(f) != 1 || f.Get("active") != "false" {
			return nil
		}
		l["active"] = false
		return l
	case strings.HasPrefix(path, "/v1/checkout/sessions/"):
		for _, v := range s.sessions {
			if path == "/v1/checkout/sessions/"+v["id"].(string)+"/expire" && v["status"] == "open" {
				v["status"] = "expired"
				return v
			}
		}
	case path == "/v1/refunds":
		pi := f.Get("payment_intent")
		for _, v := range s.refunds {
			if v["payment_intent"] == pi {
				return nil
			}
		}
		amount, e := strconv.Atoi(f.Get("amount"))
		if e != nil || amount < 1 || len(f) != 4 || f.Get("metadata[shop]") == "" || f.Get("metadata[request]") == "" {
			return nil
		}
		for _, v := range s.sessions {
			if v["payment_intent"] == pi && v["amount_total"] == amount && v["payment_status"] == "paid" {
				refund := row{"livemode": s.Live, "id": fmt.Sprintf("re_%d", len(s.refunds)+1), "payment_intent": pi, "amount": amount, "currency": "usd", "status": "succeeded", "metadata": row{"shop": f.Get("metadata[shop]"), "request": f.Get("metadata[request]")}}
				s.refunds = append(s.refunds, refund)
				return refund
			}
		}
	}
	return nil
}

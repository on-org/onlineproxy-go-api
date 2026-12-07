package mock

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"time"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

// state is everything the fake backend remembers: balance, offers, orders (= proxies) with their rotation times
// and fingerprints, recoveries, deferred orders, batch orders, subscriptions, feedback, the failure queue, the
// request log, the id counter and the clock. Mock owns it and touches it only under its lock; the handlers
// (handlers.go) get it from there.
//
// Deterministic: ids, logins, ports and rotation tokens come from one counter; time is a fixed epoch moved only
// by AdvanceClock. Money is kept in integer cents.
type state struct {
	apiKey       string
	startBalance int64
	startOffers  []Offer
	startClock   time.Time

	balance       int64 // cents
	offers        []*Offer
	orders        map[int64]*Order
	recoveries    map[int64]*recovery
	feedback      map[int64]*feedback // by order id
	deferred      []*deferred
	subscriptions []*subscription
	batches       map[int64]time.Time
	requests      []Request
	failures      []failure
	seq           int64
	now           time.Time
}

// Offer is what the mock sells: one offer per country and type.
type Offer struct {
	// Country is ISO 3166-1 alpha-2.
	Country  string
	Type     onlineproxy.ProxyType
	Operator string
	City     string
	// Region defaults to City.
	Region   string
	Protocol []onlineproxy.Protocol
	// Prices maps a period (days: 1, 7, 14, 30) to the price of one proxy, "2.50".
	Prices map[int]string
	Stock  int
	// CityRotation is server rotation within the city; nil — true for private, false for shared.
	CityRotation *bool
}

func (o *Offer) region() string {
	if o.Region == "" {
		return o.City
	}
	return o.Region
}

func (o *Offer) cityRotation() bool {
	if o.CityRotation == nil {
		return o.Type == onlineproxy.Private
	}
	return *o.CityRotation
}

func (o Offer) clone() Offer {
	o.Protocol = append([]onlineproxy.Protocol(nil), o.Protocol...)
	prices := make(map[int]string, len(o.Prices))
	for k, v := range o.Prices {
		prices[k] = v
	}
	o.Prices = prices
	if o.CityRotation != nil {
		v := *o.CityRotation
		o.CityRotation = &v
	}
	return o
}

// Order is a bought proxy (order) as the mock stores it.
type Order struct {
	ID        int64
	ProxyID   int64
	Country   string
	Region    string
	City      string
	Operator  string
	Type      onlineproxy.ProxyType
	Protocol  onlineproxy.Protocol
	Protocols []onlineproxy.Protocol
	Login     string
	Password  string
	Host      string
	Port      int
	// Token is the 64-character rotation token.
	Token          string
	CityRotation   bool
	RotateIPFreq   int
	RotateCityFreq int
	Fingerprint    *string
	// Price in cents.
	Price  int64
	Period int
	// Periods of the offer, for prolong_period validation.
	Periods       []int
	ProlongPeriod *int
	BatchOrderID  *int64
	StartAt       time.Time
	StopAt        time.Time
	UpdatedAt     time.Time
	// Last `rotate?token=` (120 s window), `orders/{id}/rotate` (60 s), `rotate-city` (180 s).
	RotatedByTokenAt *time.Time
	RotatedByOrderAt *time.Time
	RotatedCityAt    *time.Time
	ProtocolChanges  int
}

func (o Order) clone() Order {
	o.Protocols = append([]onlineproxy.Protocol(nil), o.Protocols...)
	o.Periods = append([]int(nil), o.Periods...)
	o.Fingerprint = clonePtr(o.Fingerprint)
	o.ProlongPeriod = clonePtr(o.ProlongPeriod)
	o.BatchOrderID = clonePtr(o.BatchOrderID)
	o.RotatedByTokenAt = clonePtr(o.RotatedByTokenAt)
	o.RotatedByOrderAt = clonePtr(o.RotatedByOrderAt)
	o.RotatedCityAt = clonePtr(o.RotatedCityAt)
	return o
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// Request is one request the mock received.
type Request struct {
	Method string
	// Path relative to `/api/`, e.g. "client/v1/balance", "v1/sale/pools".
	Path string
	// Query as sent: repeated keys (`geo_country[]`) hold several values.
	Query url.Values
	// Body is the decoded JSON body, nil without one.
	Body any
	// Header is the request headers.
	Header http.Header
}

// failure is a queued failure for the next request (to path only, when set): status with body, or a non-JSON
// body when transport.
type failure struct {
	path      string
	status    int
	body      any
	transport bool
}

type recovery struct {
	id, orderID    int64
	replaceAllowed bool
	at             time.Time
}

type feedback struct {
	id, orderID          int64
	rating               *bool
	review               *string
	createdAt, updatedAt time.Time
}

type deferred struct {
	id     int64
	filter saleFilters
	period int
	price  int64
	at     time.Time
}

type subscription struct {
	id     int64
	email  string
	filter saleFilters
	period *int
	at     time.Time
}

const userID = 1

var (
	periods      = []int{1, 7, 14, 30}
	fingerprints = []string{"Windows 7", "Windows", "Linux", "MacOS X", "Android", "iOS (low speed!)"}
	// epoch is the default start of the mock clock.
	epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
)

func defaultOffers() []Offer {
	return []Offer{
		{
			Country: "DE", Type: onlineproxy.Private, Operator: "Vodafone", City: "Berlin", Region: "Land Berlin",
			Protocol: []onlineproxy.Protocol{onlineproxy.HTTP, onlineproxy.SOCKS5},
			Prices:   map[int]string{1: "2.50", 7: "12.00", 30: "40.00"}, Stock: 5,
		},
		{
			Country: "US", Type: onlineproxy.Shared, Operator: "Verizon", City: "New York", Region: "New York",
			Protocol: []onlineproxy.Protocol{onlineproxy.HTTP, onlineproxy.SOCKS5},
			Prices:   map[int]string{1: "0.90", 7: "5.00", 30: "18.00"}, Stock: 5,
		},
	}
}

var moneyRe = regexp.MustCompile(`^(-?)(\d+)(?:\.(\d{1,2}))?$`)

// toCents: "2.50" → 250; only plain decimals with at most 2 fraction digits, else ok is false.
func toCents(money string) (int64, bool) {
	m := moneyRe.FindStringSubmatch(money)
	if m == nil {
		return 0, false
	}
	whole, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil {
		return 0, false
	}
	frac, _ := strconv.ParseInt((m[3] + "00")[:2], 10, 64)
	cents := whole*100 + frac
	if m[1] == "-" {
		cents = -cents
	}
	return cents, true
}

// fromCents: 250 → "2.50".
func fromCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// iso is the form the backend sends: `YYYY-MM-DDTHH:MM:SS.000000Z`.
func iso(t time.Time) string {
	return t.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05.000000Z")
}

func mustCents(what, amount string) int64 {
	cents, ok := toCents(amount)
	if !ok {
		panic(fmt.Sprintf("mock: %s must be a decimal string like \"2.50\", got %q", what, amount))
	}
	return cents
}

func newState(o options) *state {
	s := &state{
		apiKey:       o.apiKey,
		startBalance: mustCents("balance", o.balance),
		startOffers:  o.offers,
		startClock:   o.clock.UTC().Truncate(time.Second),
	}
	for _, offer := range o.offers {
		for _, price := range offer.Prices {
			mustCents("offer price", price)
		}
	}
	s.reset()
	return s
}

func (s *state) reset() {
	s.balance = s.startBalance
	s.offers = nil
	for _, o := range s.startOffers {
		c := o.clone()
		s.offers = append(s.offers, &c)
	}
	s.orders = map[int64]*Order{}
	s.recoveries = map[int64]*recovery{}
	s.feedback = map[int64]*feedback{}
	s.deferred = nil
	s.subscriptions = nil
	s.batches = map[int64]time.Time{}
	s.requests = nil
	s.failures = nil
	s.seq = 0
	s.now = s.startClock
}

func (s *state) nextID() int64 {
	s.seq++
	return s.seq
}

// takeFailure removes and returns the first queued failure that applies to path.
func (s *state) takeFailure(path string) (failure, bool) {
	for i, f := range s.failures {
		if f.path == "" || f.path == path {
			s.failures = append(s.failures[:i:i], s.failures[i+1:]...)
			return f, true
		}
	}
	return failure{}, false
}

// active: the order is running now (started, not expired).
func (s *state) active(o *Order) bool { return o.StopAt.After(s.now) }

// sortedOrders returns the orders by id, oldest first.
func (s *state) sortedOrders() []*Order {
	out := make([]*Order, 0, len(s.orders))
	for _, o := range s.orders {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// buy buys one proxy of offer for period at price cents: stock −1, balance −price.
func (s *state) buy(offer *Offer, period int, price int64, protocol onlineproxy.Protocol, batchOrderID *int64) *Order {
	id := s.nextID()
	offer.Stock--
	s.balance -= price
	var offered []int
	for _, p := range periods {
		if _, ok := offer.Prices[p]; ok {
			offered = append(offered, p)
		}
	}
	o := &Order{
		ID: id, ProxyID: 10_000 + id,
		Country: offer.Country, Region: offer.region(), City: offer.City, Operator: offer.Operator, Type: offer.Type,
		Protocol: protocol, Protocols: append([]onlineproxy.Protocol(nil), offer.Protocol...),
		Login: fmt.Sprintf("user%d", id), Password: fmt.Sprintf("pass%d", id),
		Host: fmt.Sprintf("proxy%d.mock.invalid", id), Port: 10_000 + int(id),
		Token:        "t" + fmt.Sprintf("%063d", id),
		CityRotation: offer.cityRotation(),
		Price:        price, Period: period, Periods: offered, BatchOrderID: batchOrderID,
		StartAt: s.now, StopAt: s.now.Add(time.Duration(period) * 24 * time.Hour), UpdatedAt: s.now,
	}
	s.orders[id] = o
	return o
}

func (s *state) findOffer(country string, typ onlineproxy.ProxyType) *Offer {
	for _, o := range s.offers {
		if o.Country == country && o.Type == typ {
			return o
		}
	}
	return nil
}

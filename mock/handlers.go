package mock

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

// The mock's routes: method + path (relative to `/api/`) → handler. A handler gets the state, the request and the
// path id and returns the HTTP answer the real backend would send. Shapes follow `openapi/*.yml` and the live
// captures; behaviour follows CONVENTIONS.md "Backend facts". Auth, queued failures and unknown routes are the
// transport's job (mock.go), not the handlers'.

type obj = map[string]any

// reply is an HTTP answer: a JSON body (nil for 204), or a non-JSON text body.
type reply struct {
	status int
	json   any
	text   string
	header http.Header
}

type handler func(s *state, r *Request, id int64) reply

type route struct {
	methods []string
	pattern *regexp.Regexp
	handler handler
	// public routes answer without a bearer token.
	public bool
}

const (
	minPrice    = 30 // cents
	feePercent  = 30
	perPage     = 15
	site        = "https://onlineproxy.io/api/"
	maxSubs     = 25
	maxPriceCts = 99_999_999
)

var cityFreqs = []int{0, 2, 8, 12, 24}

// ----- replies -----

func ok(v any) reply      { return reply{status: http.StatusOK, json: v} }
func created(v any) reply { return reply{status: http.StatusCreated, json: v} }

func fail(status int, message string) reply {
	return reply{status: status, json: obj{"message": message}}
}

func notFound(model string) reply { return fail(http.StatusNotFound, model+" not found.") }

// errs is a Laravel validation error bag: field → messages, in the order the fields failed.
type errs struct {
	keys []string
	m    map[string][]string
}

func (e *errs) set(field, message string) {
	if e.m == nil {
		e.m = map[string][]string{}
	}
	if _, ok := e.m[field]; !ok {
		e.keys = append(e.keys, field)
	}
	e.m[field] = []string{message}
}

func (e *errs) any() bool { return len(e.keys) > 0 }

// invalid is a 422 in Laravel's shape: `message` is the first error plus "(and N more errors)".
func invalid(e errs) reply {
	var all []string
	for _, k := range e.keys {
		all = append(all, e.m[k]...)
	}
	message := "The given data was invalid."
	if len(all) > 0 {
		message = all[0]
	}
	if more := len(all) - 1; more > 0 {
		s := "s"
		if more == 1 {
			s = ""
		}
		message = fmt.Sprintf("%s (and %d more error%s)", all[0], more, s)
	}
	return reply{status: http.StatusUnprocessableEntity, json: obj{"message": message, "errors": e.m}}
}

func invalidOne(field, message string) reply {
	var e errs
	e.set(field, message)
	return invalid(e)
}

// cooldown is a 429 for a per-proxy cooldown (remaining seconds in the message and Retry-After), or nil.
func cooldown(s *state, last *time.Time, window int64) *reply {
	if last == nil {
		return nil
	}
	passed := int64(s.now.Sub(*last) / time.Second)
	if passed >= window {
		return nil
	}
	left := strconv.FormatInt(window-passed, 10)
	r := fail(http.StatusTooManyRequests, "Too many attempts. Try again in "+left+" seconds.")
	r.header = http.Header{"Retry-After": {left}}
	return &r
}

// ----- request reading -----

func bodyOf(r *Request) map[string]any {
	if m, ok := r.Body.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func qone(r *Request, key string) (string, bool) {
	v, ok := r.Query[key]
	if !ok || len(v) == 0 {
		return "", false
	}
	return v[0], true
}

var (
	boolTrue = []string{"1", "true", "on", "yes"}
	boolAny  = []string{"1", "true", "on", "yes", "0", "false", "off", "no"}
)

// filter is a wire filter as in requests: lists (empty = any) and city_rotation.
type filter struct {
	country, region, city, operator, typ, protocol []string
	cityRotation                                   bool
}

var listKeys = []string{"geo_country", "geo_region", "geo_city", "geo_operator", "type", "protocol"}

func (f *filter) list(key string) *[]string {
	return map[string]*[]string{
		"geo_country": &f.country, "geo_region": &f.region, "geo_city": &f.city,
		"geo_operator": &f.operator, "type": &f.typ, "protocol": &f.protocol,
	}[key]
}

func queryFilter(r *Request, prefix string) filter {
	var f filter
	for _, k := range listKeys {
		key := k
		if prefix != "" {
			key = prefix + "[" + k + "]"
		}
		*f.list(k) = r.Query[key+"[]"]
	}
	return f
}

// bodyFilter reads `filters` of a JSON body; a list that is not a list of strings is a 422 error.
func bodyFilter(body map[string]any, e *errs) filter {
	var f filter
	raw, present := body["filters"]
	if !present || raw == nil {
		return f
	}
	m, ok := raw.(map[string]any)
	if !ok {
		e.set("filters", "The filters field must be an array.")
		return f
	}
	for _, k := range listKeys {
		v, present := m[k]
		if !present || v == nil {
			continue
		}
		items, ok := v.([]any)
		var values []string
		for _, item := range items {
			s, isString := item.(string)
			ok = ok && isString
			values = append(values, s)
		}
		if !ok {
			e.set("filters."+k, "The filters."+k+" field must be an array.")
			continue
		}
		*f.list(k) = values
	}
	if v, present := m["city_rotation"]; present {
		switch b := v.(type) {
		case bool:
			f.cityRotation = b
		default:
			s := fmt.Sprint(v)
			if slices.Contains(boolAny, s) {
				f.cityRotation = slices.Contains(boolTrue, s)
			} else {
				e.set("filters.city_rotation", "The filters.city_rotation field must be true or false.")
			}
		}
	}
	return f
}

var intRe = regexp.MustCompile(`^-?\d+$`)

// intIn is Laravel's `integer` + `in` rule on a body or query value.
func intIn(v any, allowed []int) (int, bool) {
	var n int
	switch x := v.(type) {
	case float64:
		if x != float64(int(x)) {
			return 0, false
		}
		n = int(x)
	case string:
		if !intRe.MatchString(x) {
			return 0, false
		}
		n, _ = strconv.Atoi(x)
	default:
		return 0, false
	}
	return n, slices.Contains(allowed, n)
}

func between(lo, hi int) []int {
	var out []int
	for i := lo; i <= hi; i++ {
		out = append(out, i)
	}
	return out
}

var priceRe = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)

// price reads a money string from the body (a JSON number is rejected) or the query: positive, ≤ 999999.99.
func price(v any, present bool, e *errs) int64 {
	if !present || v == nil || v == "" {
		e.set("price", "The price field is required.")
		return 0
	}
	s, isString := v.(string)
	var cents int64
	if isString && priceRe.MatchString(s) {
		cents, _ = toCents(s)
	}
	if cents <= 0 || cents > maxPriceCts {
		e.set("price", "The price field format is invalid.")
		return 0
	}
	return cents
}

func period(v any, present bool, e *errs, required bool) int {
	if !present || v == nil || v == "" {
		if required {
			e.set("period", "The period field is required.")
		}
		return 0
	}
	p, ok := intIn(v, periods)
	if !ok {
		e.set("period", "The selected period is invalid.")
		return 0
	}
	return p
}

func field(m map[string]any, key string) (any, bool) {
	v, ok := m[key]
	return v, ok
}

func query(r *Request, key string) (any, bool) {
	v, ok := qone(r, key)
	return v, ok
}

// ----- catalog -----

func has(list []string, v string) bool { return len(list) == 0 || slices.Contains(list, v) }

func matches(o *Offer, f filter) bool {
	protocolOK := len(f.protocol) == 0
	for _, p := range o.Protocol {
		protocolOK = protocolOK || slices.Contains(f.protocol, string(p))
	}
	return has(f.country, o.Country) && has(f.region, o.region()) && has(f.city, o.City) &&
		has(f.operator, o.Operator) && has(f.typ, string(o.Type)) && protocolOK &&
		(!f.cityRotation || o.cityRotation())
}

func inStock(s *state, f filter) []*Offer {
	var out []*Offer
	for _, o := range s.offers {
		if o.Stock > 0 && matches(o, f) {
			out = append(out, o)
		}
	}
	return out
}

func offerPrice(o *Offer, p int) (int64, bool) {
	v, ok := o.Prices[p]
	if !ok {
		return 0, false
	}
	return toCents(v)
}

// lowest is the minimum price of p among offers, cents; ok is false when none sells it.
func lowest(offers []*Offer, p int) (int64, bool) {
	var best int64
	found := false
	for _, o := range offers {
		if c, ok := offerPrice(o, p); ok && (!found || c < best) {
			best, found = c, true
		}
	}
	return best, found
}

func unique[T any](values []T, key func(T) string) []T {
	out := []T{}
	seen := map[string]bool{}
	for _, v := range values {
		if k := key(v); !seen[k] {
			seen[k] = true
			out = append(out, v)
		}
	}
	return out
}

func self(s string) string { return s }

// pickProtocol is the protocol a purchase gets: the first one of the offer the filter allows.
func pickProtocol(o *Offer, f filter) onlineproxy.Protocol {
	for _, p := range o.Protocol {
		if len(f.protocol) == 0 || slices.Contains(f.protocol, string(p)) {
			return p
		}
	}
	if len(o.Protocol) > 0 {
		return o.Protocol[0]
	}
	return onlineproxy.HTTP
}

// saleFilters are filters as the server stores them: every key present.
type saleFilters struct {
	GeoCountry   []string `json:"geo_country"`
	GeoRegion    []string `json:"geo_region"`
	GeoCity      []string `json:"geo_city"`
	GeoOperator  []string `json:"geo_operator"`
	Type         []string `json:"type"`
	Protocol     []string `json:"protocol"`
	CityRotation bool     `json:"city_rotation"`
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func (f filter) stored() saleFilters {
	return saleFilters{nonNil(f.country), nonNil(f.region), nonNil(f.city), nonNil(f.operator), nonNil(f.typ), nonNil(f.protocol), f.cityRotation}
}

// ----- views -----

func timeOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return iso(*t)
}

func proxyView(o *Order) obj {
	return obj{
		"id": o.ID, "login": o.Login, "password": o.Password, "protocol": o.Protocol, "host": o.Host, "port": o.Port,
		"geo_country": o.Country, "geo_city": o.City, "geo_operator": o.Operator, "private": o.Type == onlineproxy.Private,
		"rotate_ip_url": site + "client/v1/rotate?token=" + o.Token, "rotate_ip_freq": o.RotateIPFreq,
		"rotate_ip_freq_options": nil, "city_rotation": o.CityRotation, "rotate_city_freq": o.RotateCityFreq,
		"start_at": iso(o.StartAt), "stop_at": iso(o.StopAt),
	}
}

func orderView(o *Order) obj {
	fee := max(minPrice, (o.Price*feePercent+50)/100)
	var rotatedAt *time.Time
	for _, t := range []*time.Time{o.RotatedByTokenAt, o.RotatedByOrderAt} {
		if t != nil && (rotatedAt == nil || t.After(*rotatedAt)) {
			rotatedAt = t
		}
	}
	return obj{
		"id": o.ID, "proxy_id": o.ProxyID, "user_id": userID, "login": o.Login, "password": o.Password,
		"protocol": o.Protocol, "host": o.Host, "port": o.Port, "ip_version": "IPv4", "private": o.Type == onlineproxy.Private,
		"geo_country": o.Country, "geo_region": o.Region, "geo_city": o.City, "geo_operator": o.Operator,
		"rotate_ip_token": o.Token, "rotate_ip_freq": o.RotateIPFreq, "ip_rotated_at": timeOrNil(rotatedAt),
		"city_rotation": o.CityRotation, "rotate_city_freq": o.RotateCityFreq, "city_rotated_at": timeOrNil(o.RotatedCityAt),
		"credentials_changed_at": nil, "credentials_change_seen_at": nil, "fingerprint": o.Fingerprint,
		"price": fromCents(o.Price), "fee": fromCents(fee), "income": fromCents(o.Price - fee), "bonus": nil,
		"prolong_period": o.ProlongPeriod, "prolong_status": nil, "prolong_order_id": nil, "period": o.Period,
		"batch_order_id": o.BatchOrderID, "stop_at": iso(o.StopAt), "created_at": iso(o.StartAt), "updated_at": iso(o.UpdatedAt),
	}
}

func buyerOrderView(o *Order) obj {
	v := orderView(o)
	v["proxy"] = obj{"id": o.ProxyID, "hostname": nil}
	v["cashback"] = nil
	v["debit_bonus_transaction"] = nil
	v["credit_bonus_transaction"] = nil
	return v
}

// ----- client API -----

func balance(s *state, _ *Request, _ int64) reply { return ok(obj{"balance": fromCents(s.balance)}) }

// orderedObject is a JSON object with keys in the given order (encoding/json sorts map keys as strings).
type orderedObject struct {
	keys   []string
	values []any
}

func (o orderedObject) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(k)
		value, err := json.Marshal(o.values[i])
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

func filters(s *state, r *Request, _ int64) reply {
	offers := inStock(s, queryFilter(r, ""))
	var countries, regions, types, protocols []string
	var cities, operators []obj
	for _, o := range offers {
		countries = append(countries, o.Country)
		regions = append(regions, o.region())
		cities = append(cities, obj{"geo_city": o.City, "geo_country": o.Country})
		operators = append(operators, obj{"geo_operator": o.Operator, "geo_country": o.Country})
		types = append(types, string(o.Type))
		for _, p := range o.Protocol {
			protocols = append(protocols, string(p))
		}
	}
	countries = unique(countries, self)
	// The backend de-duplicates with array_unique and keeps the keys: reproduce the object form for > 2 countries.
	var geoCountry any = countries
	if len(countries) > 2 {
		o := orderedObject{}
		for i, c := range countries {
			o.keys = append(o.keys, strconv.Itoa(i*2))
			o.values = append(o.values, c)
		}
		geoCountry = o
	}
	pair := func(a, b string) func(obj) string {
		return func(o obj) string { return fmt.Sprint(o[a], "|", o[b]) }
	}
	return ok(obj{
		"geo_country":  geoCountry,
		"geo_region":   unique(regions, self),
		"geo_city":     unique(cities, pair("geo_city", "geo_country")),
		"geo_operator": unique(operators, pair("geo_operator", "geo_country")),
		"type":         unique(types, self),
		"protocol":     unique(protocols, self),
	})
}

func tariffs(s *state, r *Request, _ int64) reply {
	offers := inStock(s, queryFilter(r, ""))
	out := []obj{}
	for _, p := range periods {
		if c, found := lowest(offers, p); found {
			out = append(out, obj{"period": p, "price": fromCents(c)})
		}
	}
	return ok(out)
}

func order(s *state, r *Request, _ int64) reply {
	body := bodyOf(r)
	var e errs
	f := bodyFilter(body, &e)
	v, present := field(body, "period")
	p := period(v, present, &e, true)
	v, present = field(body, "price")
	cents := price(v, present, &e)
	if e.any() {
		return invalid(e)
	}
	offers := inStock(s, f)
	low, found := lowest(offers, p)
	if !found || low != cents {
		return fail(http.StatusBadRequest, "No proxies available to order")
	}
	if s.balance < cents {
		return fail(http.StatusBadRequest, "Low Balance")
	}
	for _, o := range offers {
		if c, _ := offerPrice(o, p); c == low {
			return created(proxyView(s.buy(o, p, cents, pickProtocol(o, f), nil)))
		}
	}
	return fail(http.StatusBadRequest, "No proxies available to order")
}

func proxies(s *state, r *Request, _ int64) reply {
	expired, set := qone(r, "expired")
	if set && expired != "0" && expired != "1" {
		return invalidOne("expired", "The selected expired is invalid.")
	}
	out := []obj{}
	for _, o := range s.sortedOrders() {
		if s.active(o) != (expired == "1") {
			out = append(out, proxyView(o))
		}
	}
	return ok(out)
}

func validateFreqs(o *Order, body map[string]any, e *errs) {
	if v, present := body["rotate_ip_freq"]; present {
		n, isNum := v.(float64)
		switch {
		case !isNum || n != float64(int(n)):
			e.set("rotate_ip_freq", "The rotate ip freq field must be an integer.")
		case n > 60:
			e.set("rotate_ip_freq", "The rotate ip freq must not be greater than 60.")
		case n < 0:
			e.set("rotate_ip_freq", "The rotate ip freq must be at least 0.")
		}
	}
	if v, present := body["rotate_city_freq"]; present {
		n, valid := intIn(v, cityFreqs)
		switch {
		case !valid:
			e.set("rotate_city_freq", "The selected rotate city freq is invalid.")
		case n != 0 && !o.CityRotation:
			e.set("rotate_city_freq", "Proxy does not support server rotation within the city.")
		}
	}
}

func applyFreqs(s *state, o *Order, body map[string]any) {
	if v, present := body["rotate_ip_freq"]; present {
		o.RotateIPFreq = int(v.(float64))
	}
	if v, present := body["rotate_city_freq"]; present {
		o.RotateCityFreq, _ = intIn(v, cityFreqs)
	}
	o.UpdatedAt = s.now
}

func updateProxy(s *state, r *Request, o *Order) reply {
	body := bodyOf(r)
	var e errs
	validateFreqs(o, body, &e)
	if e.any() {
		return invalid(e)
	}
	if !s.active(o) {
		return fail(http.StatusBadRequest, "Proxy expired.")
	}
	applyFreqs(s, o, body)
	return ok(proxyView(o))
}

func rotateCity(s *state, _ *Request, o *Order) reply {
	if !o.CityRotation {
		return fail(http.StatusBadRequest, "Proxy does not support server rotation within the city.")
	}
	if !s.active(o) {
		return fail(http.StatusBadRequest, "Order is not on sale")
	}
	if wait := cooldown(s, o.RotatedCityAt, 180); wait != nil {
		return *wait
	}
	o.RotatedCityAt = clonePtr(&s.now)
	return reply{status: http.StatusAccepted, json: obj{"message": "Proxy server within the city will be changed soon."}}
}

func fingerprintProfiles(_ *state, _ *Request, o *Order) reply {
	if o.Type != onlineproxy.Private {
		return fail(http.StatusBadRequest, "Provider doesn't support fingerprint.")
	}
	return ok(obj{"profiles": fingerprints, "current": o.Fingerprint})
}

func setFingerprint(s *state, r *Request, o *Order) reply {
	value, present := bodyOf(r)["fingerprint"]
	if !present {
		return invalidOne("fingerprint", "The fingerprint field must be present.")
	}
	if o.Type != onlineproxy.Private {
		if value == nil {
			return fail(http.StatusBadRequest, "Provider doesn't support fingerprint.")
		}
		return invalidOne("fingerprint", "Provider doesn't support fingerprint.")
	}
	name, isString := value.(string)
	if value != nil && (!isString || !slices.Contains(fingerprints, name)) {
		return invalidOne("fingerprint", "Invalid fingerprint value.")
	}
	if !s.active(o) {
		return fail(http.StatusBadRequest, "Order is not on sale")
	}
	o.Fingerprint = nil
	if value != nil {
		o.Fingerprint = &name
	}
	o.UpdatedAt = s.now
	return reply{status: http.StatusNoContent}
}

func rotateByToken(s *state, r *Request, _ int64) reply {
	value, present := bodyOf(r)["token"]
	if !present || value == nil {
		value, present = query(r, "token")
	}
	if !present || value == nil || value == "" {
		return invalidOne("token", "The token field is required.")
	}
	token, isString := value.(string)
	if !isString {
		return invalidOne("token", "The token field must be a string.")
	}
	if len(token) != 64 {
		return invalidOne("token", "The token field must be 64 characters.")
	}
	for _, o := range s.orders {
		if o.Token != token || !s.active(o) {
			continue
		}
		if wait := cooldown(s, o.RotatedByTokenAt, 120); wait != nil {
			return *wait
		}
		o.RotatedByTokenAt = clonePtr(&s.now)
		return reply{status: http.StatusAccepted, json: obj{"message": "Proxy IP-address will be rotated soon."}}
	}
	return fail(http.StatusBadRequest, "Proxy expired or doesn't exist.")
}

// ----- sale -----

var catalogTypes = []onlineproxy.ProxyType{onlineproxy.Shared, onlineproxy.Private}

func catalog(s *state, _ *Request, _ int64) reply {
	var countries []string
	for _, o := range s.offers {
		countries = append(countries, o.Country)
	}
	priceOf := func(country string, typ onlineproxy.ProxyType, ps []int) any {
		var offers []*Offer
		for _, o := range s.offers {
			if o.Country == country && o.Type == typ && o.Stock > 0 {
				offers = append(offers, o)
			}
		}
		var best int64
		found := false
		for _, p := range ps {
			if c, ok := lowest(offers, p); ok && (!found || c < best) {
				best, found = c, true
			}
		}
		if !found {
			return nil
		}
		return fromCents(best)
	}
	typesOf := func(country string, ps []int) []obj {
		var out []obj
		for _, typ := range catalogTypes {
			out = append(out, obj{"type": typ, "price": priceOf(country, typ, ps)})
		}
		return out
	}
	out := []obj{}
	for _, country := range unique(countries, self) {
		var byPeriod []obj
		for _, p := range []int{1, 7, 30} {
			byPeriod = append(byPeriod, obj{"period": p, "types": typesOf(country, []int{p})})
		}
		out = append(out, obj{"country": country, "types": typesOf(country, []int{1, 7, 30}), "periods": byPeriod})
	}
	return ok(out)
}

func countries(s *state, _ *Request, _ int64) reply {
	var out []string
	for _, o := range s.offers {
		out = append(out, o.Country)
	}
	out = unique(out, self)
	slices.Sort(out)
	return ok(obj{"data": out})
}

func pools(s *state, r *Request, _ int64) reply {
	var e errs
	v, present := query(r, "period")
	p := period(v, present, &e, false)
	rotation, set := qone(r, "city_rotation")
	if set && !slices.Contains(boolAny, rotation) {
		e.set("city_rotation", "The city rotation field must be true or false.")
	}
	if e.any() {
		return invalid(e)
	}
	f := queryFilter(r, "")
	f.cityRotation = set && slices.Contains(boolTrue, rotation)
	ps := periods
	if p != 0 {
		ps = []int{p}
	}
	type item struct {
		country string
		typ     onlineproxy.ProxyType
		count   int
		price   int64
		period  int
	}
	var items []*item
	for _, per := range ps {
		for _, o := range inStock(s, f) {
			c, ok := offerPrice(o, per)
			if !ok {
				continue
			}
			i := slices.IndexFunc(items, func(i *item) bool {
				return i.period == per && i.country == o.Country && i.typ == o.Type && i.price == c
			})
			if i >= 0 {
				items[i].count += o.Stock
			} else {
				items = append(items, &item{o.Country, o.Type, o.Stock, c, per})
			}
		}
	}
	out := []obj{}
	for _, i := range items {
		out = append(out, obj{"filters": obj{"geo_country": i.country, "type": i.typ}, "count": i.count, "price": fromCents(i.price), "period": i.period})
	}
	return ok(obj{"data": out})
}

// pool is the in-stock offers of the pool with exactly cents for p, and their total stock.
func pool(s *state, f filter, p int, cents int64) ([]*Offer, int) {
	var offers []*Offer
	stock := 0
	for _, o := range inStock(s, f) {
		if c, ok := offerPrice(o, p); ok && c == cents {
			offers = append(offers, o)
			stock += o.Stock
		}
	}
	return offers, stock
}

func offer(s *state, r *Request, _ int64) reply {
	var e errs
	typ, _ := qone(r, "filters[type]")
	if typ == "" {
		e.set("filters.type", "The filters.type field is required.")
	} else if typ != "private" && typ != "shared" {
		e.set("filters.type", "The selected filters.type is invalid.")
	}
	v, present := query(r, "period")
	p := period(v, present, &e, true)
	v, present = query(r, "price")
	cents := price(v, present, &e)
	countRaw, set := qone(r, "count")
	count, valid := intIn(countRaw, between(1, 10))
	if !set {
		e.set("count", "The count field is required.")
	} else if !valid {
		e.set("count", "The count field must be between 1 and 10.")
	}
	if e.any() {
		return invalid(e)
	}
	f := queryFilter(r, "filters")
	f.typ = []string{typ}
	rotation, set := qone(r, "filters[city_rotation]")
	f.cityRotation = set && slices.Contains(boolTrue, rotation)
	offers, stock := pool(s, f, p, cents)
	if stock < count {
		return fail(http.StatusBadRequest, "No proxies available to order")
	}
	var cities, operators []string
	for _, o := range offers {
		cities = append(cities, o.City)
		operators = append(operators, o.Operator)
	}
	isPrivate := typ == "private"
	rotate := obj{"configurable": false, "freq": []int{5, 10, 15}}
	if isPrivate {
		rotate = obj{"configurable": true, "freq": nil}
	}
	return ok(obj{
		"geo_city": unique(cities, self), "geo_operator": unique(operators, self), "rotate": rotate,
		"network": []string{"4g"}, "vpn": false, "fingerprint_supported": isPrivate,
	})
}

// saleBody reads the body of sale/order and deferred-orders: filters, period, price, showcase ids.
func saleBody(r *Request) (filter, int, int64, errs) {
	body := bodyOf(r)
	var e errs
	f := bodyFilter(body, &e)
	v, present := field(body, "period")
	p := period(v, present, &e, true)
	v, present = field(body, "price")
	cents := price(v, present, &e)
	hasProxy := body["proxy_id"] != nil
	hasShop := body["referrer_shop_id"] != nil
	switch {
	case hasProxy && !hasShop:
		e.set("referrer_shop_id", "The referrer shop id field is required when proxy id is present.")
	case hasShop && !hasProxy:
		e.set("proxy_id", "The proxy id field is required when referrer shop id is present.")
	case hasProxy && hasShop:
		// Showcases are not modelled: no proxy belongs to a seller.
		e.set("proxy_id", "The proxy_id is invalid.")
	}
	return f, p, cents, e
}

func saleOrder(s *state, r *Request, _ int64) reply {
	f, p, cents, e := saleBody(r)
	if e.any() {
		return invalid(e)
	}
	offers, _ := pool(s, f, p, cents)
	if len(offers) == 0 || cents < minPrice {
		return fail(http.StatusBadRequest, "No proxies available to order")
	}
	if s.balance < cents {
		return fail(http.StatusBadRequest, "Insufficient funds.")
	}
	return created(obj{"data": orderView(s.buy(offers[0], p, cents, pickProtocol(offers[0], f), nil))})
}

func batchOrder(s *state, r *Request, _ int64) reply {
	body := bodyOf(r)
	var e errs
	f := bodyFilter(body, &e)
	v, present := field(body, "period")
	p := period(v, present, &e, true)
	v, present = field(body, "price")
	cents := price(v, present, &e)
	countRaw, set := body["count"]
	count, valid := intIn(countRaw, between(2, 10))
	if !set {
		e.set("count", "The count field is required.")
	} else if !valid {
		e.set("count", "The count field must be between 2 and 10.")
	}
	if e.any() {
		return invalid(e)
	}
	offers, stock := pool(s, f, p, cents)
	if stock < count || cents < minPrice {
		return fail(http.StatusBadRequest, "No proxies available to order")
	}
	if s.balance < cents*int64(count) {
		return fail(http.StatusBadRequest, "Insufficient funds.")
	}
	// The real job runs in the background; the mock buys all count at once (all or nothing).
	id := s.nextID()
	s.batches[id] = s.now
	for i := 0; i < count; i++ {
		for _, o := range offers {
			if o.Stock > 0 {
				s.buy(o, p, cents, pickProtocol(o, f), clonePtr(&id))
				break
			}
		}
	}
	return created(obj{"data": obj{
		"id": id, "user_id": userID, "filters": f.stored(), "period": p, "price": fromCents(cents), "count": count,
		"status": "new", "created_at": iso(s.now), "updated_at": iso(s.now),
	}})
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+$`)

func subscriptionView(sub *subscription) obj {
	return obj{
		"id": sub.id, "user_id": userID, "email": sub.email, "filters": sub.filter, "period": sub.period,
		"check_at": nil, "satisfied_at": nil, "created_at": iso(sub.at), "updated_at": iso(sub.at),
	}
}

func subscribe(s *state, r *Request, _ int64) reply {
	body := bodyOf(r)
	var e errs
	f := bodyFilter(body, &e)
	v, present := field(body, "period")
	p := period(v, present, &e, false)
	email, isString := body["email"].(string)
	if body["email"] == nil || body["email"] == "" {
		e.set("email", "The email field is required.")
	} else if !isString || !emailRe.MatchString(email) {
		e.set("email", "The email field must be a valid email address.")
	}
	if e.any() {
		return invalid(e)
	}
	for _, o := range inStock(s, f) {
		if _, ok := offerPrice(o, p); (p == 0 && len(o.Prices) > 0) || ok {
			return fail(http.StatusBadRequest, "Proxy in stock")
		}
	}
	var per *int
	if p != 0 {
		per = &p
	}
	stored := f.stored()
	for _, sub := range s.subscriptions {
		if sub.email == email && reflect.DeepEqual(sub.period, per) && reflect.DeepEqual(sub.filter, stored) {
			return ok(obj{"data": subscriptionView(sub)})
		}
	}
	if len(s.subscriptions) >= maxSubs {
		return fail(http.StatusTooManyRequests, "The limit of 25 active subscriptions has been reached")
	}
	sub := &subscription{id: s.nextID(), email: email, filter: stored, period: per, at: s.now}
	s.subscriptions = append(s.subscriptions, sub)
	return created(obj{"data": subscriptionView(sub)})
}

func deferredView(d *deferred) obj {
	return obj{
		"id": d.id, "user_id": userID, "payment_order_id": nil, "shop_user_id": nil, "proxy_id": nil,
		"filters": d.filter, "period": d.period, "price": fromCents(d.price), "test_allow_real": false,
		// Nothing links it to a top-up in the mock, so it stays `new`.
		"status": "new", "order_id": nil, "created_at": iso(d.at), "updated_at": iso(d.at),
	}
}

var deferredStatuses = []string{"new", "pending", "success", "missing", "low_balance", "failed", "expired"}

func deferredOrders(s *state, r *Request, _ int64) reply {
	var e errs
	status, statusSet := qone(r, "status")
	recent, recentSet := qone(r, "recent")
	if statusSet && !slices.Contains(deferredStatuses, status) {
		e.set("status", "The selected status is invalid.")
	}
	if recentSet && recent != "0" && recent != "1" {
		e.set("recent", "The recent field must be true or false.")
	}
	if e.any() {
		return invalid(e)
	}
	out := []obj{}
	for _, d := range s.deferred {
		if statusSet && status != "new" {
			continue
		}
		if recent == "1" && s.now.Sub(d.at) > 30*time.Minute {
			continue
		}
		out = append(out, deferredView(d))
	}
	return ok(obj{"data": out})
}

func createDeferredOrder(s *state, r *Request, _ int64) reply {
	f, p, cents, e := saleBody(r)
	if e.any() {
		return invalid(e)
	}
	if offers, _ := pool(s, f, p, cents); len(offers) == 0 {
		return fail(http.StatusBadRequest, "No proxies available to order")
	}
	d := &deferred{id: s.nextID(), filter: f.stored(), period: p, price: cents, at: s.now}
	s.deferred = append(s.deferred, d)
	return created(obj{"data": deferredView(d)})
}

// ----- orders -----

var zoneRe = regexp.MustCompile(`([zZ]|[+-]\d{2}:?\d{2})$`)

// parseTime reads from/to; a value without an offset is UTC+3, as on the backend.
func parseTime(v string) (time.Time, bool) {
	if !zoneRe.MatchString(v) {
		if !strings.ContainsAny(v, "T ") {
			v += "T00:00:00"
		}
		v += "+03:00"
	}
	v = strings.Replace(v, " ", "T", 1)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05Z0700"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func listOrders(s *state, r *Request, _ int64) reply {
	var e errs
	bounds := map[string]*time.Time{}
	for _, key := range []string{"from", "to"} {
		v, set := qone(r, key)
		if !set {
			continue
		}
		t, valid := parseTime(v)
		if !valid {
			e.set(key, "The "+key+" field must be a valid date.")
			continue
		}
		bounds[key] = &t
	}
	if e.any() {
		return invalid(e)
	}
	page := 1
	if v, _ := qone(r, "page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 1 {
			page = n
		}
	}
	var all []*Order
	for _, o := range s.sortedOrders() {
		if (bounds["from"] == nil || !o.StartAt.Before(*bounds["from"])) && (bounds["to"] == nil || !o.StartAt.After(*bounds["to"])) {
			all = append(all, o)
		}
	}
	slices.Reverse(all)
	total := len(all)
	lastPage := max(1, (total+perPage-1)/perPage)
	data := []obj{}
	for i := (page - 1) * perPage; i < min(page*perPage, total); i++ {
		data = append(data, buyerOrderView(all[i]))
	}
	path := site + "v1/orders/buyer"
	url := func(n int) string { return path + "?page=" + strconv.Itoa(n) }
	var prev, next, prevPage, nextPage any
	if page > 1 {
		prev, prevPage = url(page-1), page-1
	}
	if page < lastPage {
		next, nextPage = url(page+1), page+1
	}
	links := []obj{{"url": prev, "label": "&laquo; Previous", "page": prevPage, "active": false}}
	for i := 1; i <= lastPage; i++ {
		links = append(links, obj{"url": url(i), "label": strconv.Itoa(i), "page": i, "active": i == page})
	}
	links = append(links, obj{"url": next, "label": "Next &raquo;", "page": nextPage, "active": false})
	var from, to any
	if len(data) > 0 {
		from, to = (page-1)*perPage+1, (page-1)*perPage+len(data)
	}
	return ok(obj{
		"data":  data,
		"links": obj{"first": url(1), "last": url(lastPage), "prev": prev, "next": next},
		"meta": obj{
			"current_page": page, "from": from, "last_page": lastPage, "links": links, "path": path,
			"per_page": perPage, "to": to, "total": total,
		},
	})
}

func updateOrder(s *state, r *Request, o *Order) reply {
	body := bodyOf(r)
	var e errs
	validateFreqs(o, body, &e)
	prolong, prolongSet := body["prolong_period"]
	if prolongSet && prolong != nil {
		if _, valid := intIn(prolong, o.Periods); !valid {
			e.set("prolong_period", "The selected renewal period is not available.")
		}
	}
	if e.any() {
		return invalid(e)
	}
	if !s.active(o) {
		return fail(http.StatusBadRequest, "Proxy expired.")
	}
	applyFreqs(s, o, body)
	if prolongSet {
		o.ProlongPeriod = nil
		if prolong != nil {
			n, _ := intIn(prolong, o.Periods)
			o.ProlongPeriod = &n
		}
	}
	return ok(obj{"data": orderView(o)})
}

func rotateOrder(s *state, _ *Request, o *Order) reply {
	if !s.active(o) {
		return fail(http.StatusBadRequest, "Order is not on sale")
	}
	if wait := cooldown(s, o.RotatedByOrderAt, 60); wait != nil {
		return *wait
	}
	o.RotatedByOrderAt = clonePtr(&s.now)
	return reply{status: http.StatusAccepted, json: obj{"rotate_ip_available_in": 60}}
}

func credentials(s *state, _ *Request, o *Order) reply {
	if !s.active(o) {
		return fail(http.StatusBadRequest, "Order is not on sale")
	}
	return ok(obj{"data": obj{"protocol": o.Protocol, "host": o.Host, "port": o.Port, "login": o.Login, "password": o.Password}})
}

func externalIP(s *state, _ *Request, o *Order) reply {
	if !s.active(o) {
		return fail(http.StatusBadRequest, "Order is not on sale")
	}
	return ok(obj{"ip": fmt.Sprintf("192.0.2.%d", o.ID%256)})
}

func vpnConfig(s *state, _ *Request, o *Order) reply {
	if !s.active(o) {
		return fail(http.StatusBadRequest, "Order is not on sale")
	}
	return reply{
		status: http.StatusOK,
		text:   "client\ndev tun\nproto udp\nremote " + o.Host + " 1194\nauth-user-pass\n",
		header: http.Header{"Content-Type": {"text/plain; charset=UTF-8"}, "Content-Disposition": {`attachment; filename="config.ovpn"`}},
	}
}

func changeProtocol(s *state, r *Request, o *Order) reply {
	to, present := bodyOf(r)["protocol"]
	if !present || to == nil {
		return invalidOne("protocol", "The protocol field is required.")
	}
	p, _ := to.(string)
	if (p != "http" && p != "socks5") || p == string(o.Protocol) {
		return invalidOne("protocol", "The selected protocol is invalid.")
	}
	if !s.active(o) || !slices.Contains(o.Protocols, onlineproxy.Protocol(p)) || o.ProtocolChanges >= 2 {
		return fail(http.StatusBadRequest, "Protocol change is not available.")
	}
	changes := obj{"protocol": obj{"from": o.Protocol, "to": p}, "port": obj{"from": o.Port, "to": o.Port + 10_000}}
	o.Protocol = onlineproxy.Protocol(p)
	o.Port += 10_000
	o.ProtocolChanges++
	o.UpdatedAt = s.now
	id := s.nextID()
	return created(obj{"data": obj{"id": id, "order_id": o.ID, "changes": changes, "created_at": iso(s.now), "updated_at": iso(s.now)}})
}

func recoveryView(rec *recovery) obj {
	return obj{
		"id": rec.id, "order_id": rec.orderID, "replace_allowed": rec.replaceAllowed, "state": "postcheck",
		"precheck": false, "reboot": "success", "postcheck": true, "replace": nil, "replace_changes": nil,
		// The mock recovers at once: the reboot helps.
		"status": "success", "ticket_id": nil, "available_in": 0, "created_at": iso(rec.at), "updated_at": iso(rec.at),
	}
}

func recoverOrder(s *state, r *Request, o *Order) reply {
	value, present := bodyOf(r)["replace_allowed"]
	if !present || value == nil {
		return invalidOne("replace_allowed", "The replace allowed field is required.")
	}
	allowed, isBool := value.(bool)
	if !isBool {
		return invalidOne("replace_allowed", "The replace allowed field must be true or false.")
	}
	if o.Type != onlineproxy.Private {
		return fail(http.StatusBadRequest, "Recovery is not supported.")
	}
	if !s.active(o) {
		return fail(http.StatusBadRequest, "Order is not on sale")
	}
	rec := &recovery{id: s.nextID(), orderID: o.ID, replaceAllowed: allowed, at: s.now}
	s.recoveries[rec.id] = rec
	return created(obj{"data": recoveryView(rec)})
}

func getRecovery(s *state, _ *Request, id int64) reply {
	rec, found := s.recoveries[id]
	if !found {
		return notFound("ProxyRecovery")
	}
	return ok(obj{"data": recoveryView(rec)})
}

func orderFeedback(s *state, r *Request, o *Order) reply {
	body := bodyOf(r)
	var e errs
	var rating *bool
	if v, present := body["rating"]; present {
		good, bad := v == true || v == 1.0 || v == "1", v == false || v == 0.0 || v == "0"
		if good || bad {
			rating = &good
		} else {
			e.set("rating", "The rating field must be true or false.")
		}
	}
	var review *string
	if v, present := body["review"]; present {
		text, isString := v.(string)
		if !isString || len(text) < 4 || len(text) > 255 {
			e.set("review", "The review field must be between 4 and 255 characters.")
		}
		review = &text
	}
	if e.any() {
		return invalid(e)
	}
	fb, existing := s.feedback[o.ID]
	if !existing {
		fb = &feedback{id: s.nextID(), orderID: o.ID, createdAt: s.now}
		s.feedback[o.ID] = fb
	}
	if rating != nil {
		fb.rating = rating
	}
	if review != nil {
		fb.review = review
	}
	fb.updatedAt = s.now
	out := obj{"data": obj{
		"id": fb.id, "order_id": o.ID, "rating": fb.rating, "review": fb.review,
		"created_at": iso(fb.createdAt), "updated_at": iso(fb.updatedAt),
	}}
	if existing {
		return ok(out)
	}
	return created(out)
}

// ----- account -----

func payment(s *state, _ *Request, _ int64) reply {
	var spent int64
	for _, o := range s.orders {
		spent += o.Price
	}
	return ok(obj{"data": obj{
		"payment": obj{
			"id": userID, "id_user": userID, "spent": float64(spent) / 100, "income_usd": 0, "income_now": 0,
			"created_at": iso(s.now), "updated_at": iso(s.now), "balance": float64(s.balance) / 100,
		},
		"bonus": nil,
	}})
}

func checkBalance(s *state, r *Request, _ int64) reply {
	var e errs
	v, present := query(r, "price")
	cents := price(v, present, &e)
	countRaw, set := qone(r, "count")
	count, valid := intIn(countRaw, between(1, 10))
	if !set {
		e.set("count", "The count field is required.")
	} else if !valid {
		e.set("count", "The count field must be between 1 and 10.")
	}
	if e.any() {
		return invalid(e)
	}
	total := cents * int64(count)
	enough := s.balance >= total
	usage := total
	var lack int64
	if !enough {
		usage = max(s.balance, 0)
		lack = total - usage
	}
	return ok(obj{"data": obj{
		"enough": enough, "lack": fromCents(lack), "bonus_usage": "0.00", "bonus_left": "0.00", "bonus_credit": "0.00",
		"balance_usage": fromCents(usage), "balance_left": fromCents(s.balance - usage),
	}})
}

// ----- routing -----

// withOrder wraps a handler of one order: 404 for an unknown id.
func withOrder(fn func(s *state, r *Request, o *Order) reply) handler {
	return func(s *state, r *Request, id int64) reply {
		o, found := s.orders[id]
		if !found {
			return notFound("Order")
		}
		return fn(s, r, o)
	}
}

func get(pattern string, h handler) route {
	return route{[]string{http.MethodGet}, regexp.MustCompile("^" + pattern + "$"), h, false}
}

func post(pattern string, h handler) route {
	return route{[]string{http.MethodPost}, regexp.MustCompile("^" + pattern + "$"), h, false}
}

func put(pattern string, h handler) route {
	return route{[]string{http.MethodPut}, regexp.MustCompile("^" + pattern + "$"), h, false}
}

func public(r route) route {
	r.public = true
	return r
}

var routes = []route{
	// Client API
	get(`client/v1/balance`, balance),
	get(`client/v1/filters`, filters),
	get(`client/v1/tariffs`, tariffs),
	post(`client/v1/order`, order),
	get(`client/v1/proxies`, proxies),
	get(`client/v1/proxies/(\d+)`, withOrder(func(_ *state, _ *Request, o *Order) reply { return ok(proxyView(o)) })),
	put(`client/v1/proxies/(\d+)`, withOrder(updateProxy)),
	post(`client/v1/proxies/(\d+)/rotate-city`, withOrder(rotateCity)),
	get(`client/v1/proxies/(\d+)/fingerprint-profiles`, withOrder(fingerprintProfiles)),
	put(`client/v1/proxies/(\d+)/fingerprint`, withOrder(setFingerprint)),
	{[]string{http.MethodGet, http.MethodPost, http.MethodPut}, regexp.MustCompile(`^client/v1/rotate$`), rotateByToken, true},

	// v1: sale
	public(get(`v1/sale/catalog`, catalog)),
	public(get(`v1/sale/countries`, countries)),
	get(`v1/sale/pools`, pools),
	get(`v1/sale/offer`, offer),
	post(`v1/sale/order`, saleOrder),
	post(`v1/sale/batchOrder`, batchOrder),
	post(`v1/sale/order/subscriptions`, subscribe),
	get(`v1/deferred-orders`, deferredOrders),
	post(`v1/deferred-orders`, createDeferredOrder),

	// v1: orders
	get(`v1/orders/buyer`, listOrders),
	put(`v1/orders/(\d+)`, withOrder(updateOrder)),
	post(`v1/orders/(\d+)/rotate`, withOrder(rotateOrder)),
	get(`v1/orders/(\d+)/credentials`, withOrder(credentials)),
	get(`v1/orders/(\d+)/external-ip`, withOrder(externalIP)),
	get(`v1/orders/(\d+)/vpn-config`, withOrder(vpnConfig)),
	post(`v1/orders/(\d+)/protocol-change`, withOrder(changeProtocol)),
	post(`v1/orders/(\d+)/recover`, withOrder(recoverOrder)),
	get(`v1/proxy-recoveries/(\d+)`, getRecovery),
	post(`v1/orders/(\d+)/feedback`, withOrder(orderFeedback)),

	// v1: account
	get(`v1/user/payment`, payment),
	get(`v1/user/payment/check-balance`, checkBalance),
	get(`v1/config/periods`, func(*state, *Request, int64) reply { return ok(obj{"data": periods}) }),
	get(`v1/config/fee`, func(*state, *Request, int64) reply {
		return ok(obj{"data": obj{"percent": feePercent, "min": fromCents(minPrice)}})
	}),
}

// defaultBody is the body of a status queued by FailNext without one.
func defaultBody(status int) any {
	if status == http.StatusUnprocessableEntity {
		return obj{"message": "The given data was invalid.", "errors": obj{}}
	}
	if status >= 200 && status < 300 {
		return obj{}
	}
	messages := map[int]string{
		400: "Bad Request", 401: "Unauthenticated.", 403: "This action is unauthorized.", 404: "Order not found.",
		429: "Too Many Attempts.", 456: "Banned", 500: "Server Error",
	}
	if m, found := messages[status]; found {
		return obj{"message": m}
	}
	return obj{"message": "Error"}
}

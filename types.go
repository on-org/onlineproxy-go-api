package onlineproxy

import (
	"bytes"
	"encoding/json"
)

// Wire types. They mirror the schemas of the OnlineProxy OpenAPI specs (client-v1.yml, public-v1.yml): JSON
// field names as sent by the server, nullable fields as pointers (nil = null), enums as typed strings. Money stays
// a decimal string ("2.50"), dates stay ISO-8601 strings. One client-side normalisation: the lists of
// Client().Filters, which the server may send as objects with numeric keys, become slices. `{"data": …}` wrappers
// of the v1 API are removed, except for the paginated Orders().List.

// ProxyType is `private` or `shared`.
type ProxyType string

// Protocol is `http` or `socks5`.
type Protocol string

const (
	Private ProxyType = "private"
	Shared  ProxyType = "shared"

	HTTP   Protocol = "http"
	SOCKS5 Protocol = "socks5"
)

// ProxyFilter selects proxies. Every list: empty = any value.
type ProxyFilter struct {
	// GeoCountry is uppercase ISO 3166-1 alpha-2 codes (`geo_country`).
	GeoCountry []string
	// GeoRegion is region names (`geo_region`).
	GeoRegion []string
	// GeoCity is city names (`geo_city`).
	GeoCity []string
	// GeoOperator is mobile operator names (`geo_operator`).
	GeoOperator []string
	Type        []ProxyType
	Protocol    []Protocol
}

// OrderFilter is the filter of a purchase: ProxyFilter plus CityRotation (true — only proxies with city rotation).
type OrderFilter struct {
	ProxyFilter
	CityRotation bool
}

// OfferFilter is the filter of Sale().Offer: Type is a single required value there.
type OfferFilter struct {
	GeoCountry   []string
	GeoRegion    []string
	GeoCity      []string
	GeoOperator  []string
	Protocol     []Protocol
	Type         ProxyType
	CityRotation bool
}

// ----- client (Client API) -----

// Balance is the account balance.
type Balance struct {
	// Balance in USD, a decimal string; negative when below zero.
	Balance string `json:"balance"`
}

// FilterCity is a city with its country.
type FilterCity struct {
	GeoCity    string `json:"geo_city"`
	GeoCountry string `json:"geo_country"`
}

// FilterOperator is an operator with its country.
type FilterOperator struct {
	GeoOperator string `json:"geo_operator"`
	GeoCountry  string `json:"geo_country"`
}

// AvailableFilters are the filter values of proxies available for purchase. Lists are always slices (the server
// may send objects with numeric keys).
type AvailableFilters struct {
	// GeoCountry may contain nil (a device without a country).
	GeoCountry []*string `json:"geo_country"`
	// GeoRegion may contain nil (a device without a region).
	GeoRegion   []*string        `json:"geo_region"`
	GeoCity     []FilterCity     `json:"geo_city"`
	GeoOperator []FilterOperator `json:"geo_operator"`
	Type        []ProxyType      `json:"type"`
	Protocol    []Protocol       `json:"protocol"`
}

// UnmarshalJSON accepts every list as an array or an object with numeric keys.
func (f *AvailableFilters) UnmarshalJSON(b []byte) error {
	var w struct {
		GeoCountry  listOf[*string]        `json:"geo_country"`
		GeoRegion   listOf[*string]        `json:"geo_region"`
		GeoCity     listOf[FilterCity]     `json:"geo_city"`
		GeoOperator listOf[FilterOperator] `json:"geo_operator"`
		Type        listOf[ProxyType]      `json:"type"`
		Protocol    listOf[Protocol]       `json:"protocol"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*f = AvailableFilters{
		GeoCountry: nonNil(w.GeoCountry), GeoRegion: nonNil(w.GeoRegion), GeoCity: nonNil(w.GeoCity),
		GeoOperator: nonNil(w.GeoOperator), Type: nonNil(w.Type), Protocol: nonNil(w.Protocol),
	}
	return nil
}

func nonNil[T any](l listOf[T]) []T {
	if l == nil {
		return []T{}
	}
	return l
}

// Tariff is a purchase period with its current minimum price.
type Tariff struct {
	// Period in days.
	Period int `json:"period"`
	// Price is the minimum price for the period: pass it unchanged to Client().Order.
	Price string `json:"price"`
}

// Proxy is a purchased proxy (Client API ProxyResource). Its ID is the order id of Orders().
type Proxy struct {
	ID          int64    `json:"id"`
	Login       *string  `json:"login"`
	Password    *string  `json:"password"`
	Protocol    Protocol `json:"protocol"`
	Host        string   `json:"host"`
	Port        int      `json:"port"`
	GeoCountry  string   `json:"geo_country"`
	GeoCity     *string  `json:"geo_city"`
	GeoOperator *string  `json:"geo_operator"`
	Private     bool     `json:"private"`
	// RotateIPURL is the /rotate URL with the proxy token; nil when IP rotation on demand is not supported.
	// Keep it secret.
	RotateIPURL *string `json:"rotate_ip_url"`
	// RotateIPFreq is the automatic IP rotation, minutes (0–60); 0 — off.
	RotateIPFreq int `json:"rotate_ip_freq"`
	// RotateIPFreqOptions are fixed intervals enforced by the provider; nil when configurable via RotateIPFreq
	// or unsupported.
	RotateIPFreqOptions []int `json:"rotate_ip_freq_options"`
	CityRotation        bool  `json:"city_rotation"`
	// RotateCityFreq is the city rotation frequency, hours: 0 (off), 2, 8, 12 or 24.
	RotateCityFreq int    `json:"rotate_city_freq"`
	StartAt        string `json:"start_at"`
	StopAt         string `json:"stop_at"`
}

// OrderProxyParams are the parameters of Client().Order.
type OrderProxyParams struct {
	Filters OrderFilter
	// Period in days, a Period of Client().Tariffs.
	Period int
	// Price must equal the current Price of Client().Tariffs for the same filters.
	Price string
}

// UpdateProxyParams are the parameters of Client().UpdateProxy; nil fields keep their values.
type UpdateProxyParams struct {
	// RotateIPFreq is minutes, 0–60; 0 — off.
	RotateIPFreq *int
	// RotateCityFreq is hours: 0 (off), 2, 8, 12 or 24.
	RotateCityFreq *int
}

// FingerprintProfiles are the TCP-fingerprint profiles of a private proxy.
type FingerprintProfiles struct {
	// Profiles are the values accepted by Client().SetFingerprint.
	Profiles []string `json:"profiles"`
	// Current is nil for the provider default.
	Current *string `json:"current"`
}

// ----- sale -----

// CatalogTypePrice is the price of a proxy type.
type CatalogTypePrice struct {
	Type ProxyType `json:"type"`
	// Price is nil when not in stock.
	Price *string `json:"price"`
}

// CatalogPeriod is the prices of one period.
type CatalogPeriod struct {
	// Period is 1, 7 or 30.
	Period int                `json:"period"`
	Types  []CatalogTypePrice `json:"types"`
}

// CatalogItem is the price overview of one country.
type CatalogItem struct {
	Country string `json:"country"`
	// Types: shared, then private.
	Types []CatalogTypePrice `json:"types"`
	// Periods 1, 7, 30 in this order.
	Periods []CatalogPeriod `json:"periods"`
}

// PoolFilters identify a pool.
type PoolFilters struct {
	GeoCountry string    `json:"geo_country"`
	Type       ProxyType `json:"type"`
}

// Pool is one sale pool: a period, country, type and price with the stock at that price.
type Pool struct {
	Filters PoolFilters `json:"filters"`
	// Count is the proxies available at this price.
	Count int `json:"count"`
	// Price: pass it unchanged to Sale().OrderMany / Sale().BatchOrder.
	Price  string `json:"price"`
	Period int    `json:"period"`
}

// PoolsParams are the options of Sale().Pools.
type PoolsParams struct {
	// Period is 1, 7, 14 or 30; 0 — any.
	Period int
	// CityRotation true — only offers with city rotation.
	CityRotation bool
}

// OfferParams are the parameters of Sale().Offer.
type OfferParams struct {
	Filters OfferFilter
	// Period is 1, 7, 14 or 30.
	Period int
	Price  string
	// Count is 1–10.
	Count int
}

// OfferRotate is how the IP of an offer rotates.
type OfferRotate struct {
	Configurable bool `json:"configurable"`
	// Freq is nil when configurable.
	Freq []int `json:"freq"`
}

// Offer is what purchases of a pool would get.
type Offer struct {
	GeoCity     []string `json:"geo_city"`
	GeoOperator []string `json:"geo_operator"`
	// Rotate is nil when unknown.
	Rotate *OfferRotate `json:"rotate"`
	// Network is `3g`, `4g`, `5g`.
	Network              []string `json:"network"`
	VPN                  bool     `json:"vpn"`
	FingerprintSupported bool     `json:"fingerprint_supported"`
}

// SaleOrderParams are the parameters of Sale().OrderMany and Sale().CreateDeferredOrder.
type SaleOrderParams struct {
	Filters OrderFilter
	// Period is 1, 7, 14 or 30.
	Period int
	// Price is a pool Price of Sale().Pools.
	Price string
	// ProxyID and ReferrerShopID: a showcase purchase, both together; 0 / "" — not sent.
	ProxyID        int64
	ReferrerShopID string
}

// BatchOrderParams are the parameters of Sale().BatchOrder.
type BatchOrderParams struct {
	Filters OrderFilter
	Period  int
	Price   string
	// Count is 2–10.
	Count int
}

// SubscribeParams are the parameters of Sale().Subscribe.
type SubscribeParams struct {
	Filters OrderFilter
	// Period 0 — any period.
	Period int
	Email  string
}

// SaleFilters are filters as the server stores them: every key present, empty list = any.
type SaleFilters struct {
	GeoCountry   []string    `json:"geo_country"`
	GeoRegion    []string    `json:"geo_region"`
	GeoCity      []string    `json:"geo_city"`
	GeoOperator  []string    `json:"geo_operator"`
	Type         []ProxyType `json:"type"`
	Protocol     []Protocol  `json:"protocol"`
	CityRotation bool        `json:"city_rotation"`
}

// BatchOrder is a queued purchase of several proxies.
type BatchOrder struct {
	ID      int64       `json:"id"`
	UserID  int64       `json:"user_id"`
	Filters SaleFilters `json:"filters"`
	Period  int         `json:"period"`
	Price   string      `json:"price"`
	Count   int         `json:"count"`
	// Status: new, in_progress, success, low_balance, out_of_stock, failed, expired, timeout; always `new` in the
	// create answer.
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Subscription is an e-mail notification once matching proxies are in stock.
type Subscription struct {
	ID          int64       `json:"id"`
	UserID      int64       `json:"user_id"`
	Email       string      `json:"email"`
	Filters     SaleFilters `json:"filters"`
	Period      *int        `json:"period"`
	CheckAt     *string     `json:"check_at"`
	SatisfiedAt *string     `json:"satisfied_at"`
	CreatedAt   string      `json:"created_at"`
	UpdatedAt   string      `json:"updated_at"`
}

// DeferredOrdersParams are the options of Sale().DeferredOrders.
type DeferredOrdersParams struct {
	// Status: new, pending, success, missing, low_balance, failed, expired; "" — any.
	Status string
	// Recent true — only those updated within the last 30 minutes.
	Recent bool
}

// DeferredOrder is a purchase saved to run after a balance top-up.
type DeferredOrder struct {
	ID             int64       `json:"id"`
	UserID         int64       `json:"user_id"`
	PaymentOrderID *int64      `json:"payment_order_id"`
	ShopUserID     *int64      `json:"shop_user_id"`
	ProxyID        *int64      `json:"proxy_id"`
	Filters        SaleFilters `json:"filters"`
	Period         int         `json:"period"`
	Price          string      `json:"price"`
	TestAllowReal  bool        `json:"test_allow_real"`
	// Status: new, pending, success, missing, low_balance, failed, expired.
	Status    string `json:"status"`
	OrderID   *int64 `json:"order_id"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ----- orders -----

// Order is a bought proxy (OrderResource). Money fields are decimal strings.
type Order struct {
	ID          int64    `json:"id"`
	ProxyID     int64    `json:"proxy_id"`
	UserID      int64    `json:"user_id"`
	Login       string   `json:"login"`
	Password    string   `json:"password"`
	Protocol    Protocol `json:"protocol"`
	Host        string   `json:"host"`
	Port        int      `json:"port"`
	IPVersion   string   `json:"ip_version"`
	Private     bool     `json:"private"`
	GeoCountry  string   `json:"geo_country"`
	GeoRegion   *string  `json:"geo_region"`
	GeoCity     *string  `json:"geo_city"`
	GeoOperator *string  `json:"geo_operator"`
	// RotateIPToken is nil unless the order supports configurable IP rotation.
	RotateIPToken           *string `json:"rotate_ip_token"`
	RotateIPFreq            int     `json:"rotate_ip_freq"`
	IPRotatedAt             *string `json:"ip_rotated_at"`
	CityRotation            bool    `json:"city_rotation"`
	RotateCityFreq          int     `json:"rotate_city_freq"`
	CityRotatedAt           *string `json:"city_rotated_at"`
	CredentialsChangedAt    *string `json:"credentials_changed_at"`
	CredentialsChangeSeenAt *string `json:"credentials_change_seen_at"`
	Fingerprint             *string `json:"fingerprint"`
	Price                   string  `json:"price"`
	Fee                     string  `json:"fee"`
	Income                  string  `json:"income"`
	Bonus                   *string `json:"bonus"`
	// ProlongPeriod is the auto-renewal period, days; nil — off.
	ProlongPeriod *int `json:"prolong_period"`
	// ProlongStatus: success, low_balance, missing, out_of_stock, failed; nil when none.
	ProlongStatus  *string `json:"prolong_status"`
	ProlongOrderID *int64  `json:"prolong_order_id"`
	Period         int     `json:"period"`
	BatchOrderID   *int64  `json:"batch_order_id"`
	StopAt         string  `json:"stop_at"`
	CreatedAt      *string `json:"created_at"`
	UpdatedAt      *string `json:"updated_at"`
}

// BonusTransaction is a bonus balance movement of an order.
type BonusTransaction struct {
	ID      int64 `json:"id"`
	BonusID int64 `json:"bonus_id"`
	// Type: credit or debit.
	Type   string `json:"type"`
	Kind   string `json:"kind"`
	Amount string `json:"amount"`
	Before string `json:"before"`
	After  string `json:"after"`
	// OrderID is the order.
	OrderID int64 `json:"order_id"`
	// CreatedAt is `Y-m-d H:i:s` in UTC+3, not ISO-8601.
	CreatedAt string `json:"created_at"`
}

// Cashback of an order.
type Cashback struct {
	ID        int64   `json:"id"`
	OrderID   int64   `json:"order_id"`
	Percent   *int    `json:"percent"`
	Refund    string  `json:"refund"`
	WriteOff  string  `json:"write_off"`
	UserID    *int64  `json:"user_id"`
	CreatedAt *string `json:"created_at"`
	UpdatedAt *string `json:"updated_at"`
}

// OrderProxy is the proxy of a BuyerOrder.
type OrderProxy struct {
	ID       int64   `json:"id"`
	Hostname *string `json:"hostname"`
}

// BuyerOrder is an order of Orders().List: Order plus loaded relations.
type BuyerOrder struct {
	Order
	Proxy                  OrderProxy        `json:"proxy"`
	Cashback               *Cashback         `json:"cashback"`
	DebitBonusTransaction  *BonusTransaction `json:"debit_bonus_transaction"`
	CreditBonusTransaction *BonusTransaction `json:"credit_bonus_transaction"`
}

// PageLinks are the paginator links.
type PageLinks struct {
	First string  `json:"first"`
	Last  string  `json:"last"`
	Prev  *string `json:"prev"`
	Next  *string `json:"next"`
}

// PageLink is one link of PageMeta.Links.
type PageLink struct {
	URL    *string `json:"url"`
	Label  string  `json:"label"`
	Page   *int    `json:"page"`
	Active bool    `json:"active"`
}

// PageMeta is the paginator meta.
type PageMeta struct {
	CurrentPage int `json:"current_page"`
	// From is nil on an empty page.
	From     *int       `json:"from"`
	LastPage int        `json:"last_page"`
	Links    []PageLink `json:"links"`
	Path     string     `json:"path"`
	PerPage  int        `json:"per_page"`
	// To is nil on an empty page.
	To    *int `json:"to"`
	Total int  `json:"total"`
}

// Page is a Laravel paginator page.
type Page[T any] struct {
	Data  []T       `json:"data"`
	Links PageLinks `json:"links"`
	Meta  PageMeta  `json:"meta"`
}

// OrdersListParams are the options of Orders().List.
type OrdersListParams struct {
	// From and To bound the creation time, inclusive; prefer ISO-8601 with an offset (no offset = UTC+3).
	From string
	To   string
	// Page from 1; 0 — the first.
	Page int
}

// UpdateOrderParams are the parameters of Orders().Update; nil fields keep their values.
type UpdateOrderParams struct {
	// RotateIPFreq is minutes, 0–60; 0 — off.
	RotateIPFreq *int
	// RotateCityFreq is hours: 0 (off), 2, 8, 12 or 24.
	RotateCityFreq *int
	// ProlongPeriod is the auto-renewal period, days.
	ProlongPeriod *int
	// ProlongOff turns auto-renewal off (sends `prolong_period: null`); it wins over ProlongPeriod.
	ProlongOff bool
}

// OrderRotation is the answer of Orders().Rotate.
type OrderRotation struct {
	// RotateIPAvailableIn is the seconds until the next rotation is allowed.
	RotateIPAvailableIn int `json:"rotate_ip_available_in"`
}

// Credentials are the connection settings of an order.
type Credentials struct {
	Protocol Protocol `json:"protocol"`
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Login    string   `json:"login"`
	Password string   `json:"password"`
}

// ExternalIP is the IP address seen through the proxy (IPv4 or IPv6).
type ExternalIP struct {
	IP string `json:"ip"`
}

// VpnConfig is a downloaded VPN configuration.
type VpnConfig struct {
	// ContentType is `text/plain` (.ovpn) or `application/zip`.
	ContentType string
	// Filename is from Content-Disposition, e.g. `config.ovpn`; "" when absent.
	Filename string
	Bytes    []byte
}

// Change is a changed attribute: apply To.
type Change[T any] struct {
	From T `json:"from"`
	To   T `json:"to"`
}

// ProtocolChanges are the attributes changed by a protocol change; unchanged ones are nil.
type ProtocolChanges struct {
	Protocol *Change[Protocol] `json:"protocol,omitempty"`
	Login    *Change[string]   `json:"login,omitempty"`
	Password *Change[string]   `json:"password,omitempty"`
	Host     *Change[string]   `json:"host,omitempty"`
	Port     *Change[int]      `json:"port,omitempty"`
	ProxyID  *Change[int64]    `json:"proxy_id,omitempty"`
}

// ProtocolChange is the answer of Orders().ChangeProtocol.
type ProtocolChange struct {
	ID        int64           `json:"id"`
	OrderID   int64           `json:"order_id"`
	Changes   ProtocolChanges `json:"changes"`
	CreatedAt string          `json:"created_at"`
	UpdatedAt string          `json:"updated_at"`
}

// ReplaceChanges are the attributes changed by a recovery replacement.
type ReplaceChanges struct {
	Login    *Change[string] `json:"login,omitempty"`
	Password *Change[string] `json:"password,omitempty"`
	Host     *Change[string] `json:"host,omitempty"`
	Port     *Change[int]    `json:"port,omitempty"`
}

// UnmarshalJSON accepts `[]` (nothing changed) as an empty ReplaceChanges.
func (r *ReplaceChanges) UnmarshalJSON(b []byte) error {
	if t := bytes.TrimSpace(b); len(t) > 0 && t[0] == '[' {
		*r = ReplaceChanges{}
		return nil
	}
	type plain ReplaceChanges
	return json.Unmarshal(b, (*plain)(r))
}

// ProxyRecovery is a recovery of a non-working private proxy.
type ProxyRecovery struct {
	ID             int64 `json:"id"`
	OrderID        int64 `json:"order_id"`
	ReplaceAllowed bool  `json:"replace_allowed"`
	// State: new, precheck, reboot, postcheck, replace.
	State    string `json:"state"`
	Precheck *bool  `json:"precheck"`
	// Reboot: success, throttle, fail; nil when not run.
	Reboot    *string `json:"reboot"`
	Postcheck *bool   `json:"postcheck"`
	// Replace: equipment, proxy, out_of_stock; nil when not run.
	Replace *string `json:"replace"`
	// ReplaceChanges is nil unless replaced; empty when nothing changed.
	ReplaceChanges *ReplaceChanges `json:"replace_changes"`
	// Status: success, fail, expired; nil while in progress.
	Status   *string `json:"status"`
	TicketID *int64  `json:"ticket_id"`
	// AvailableIn is the seconds until the next recovery is allowed.
	AvailableIn int     `json:"available_in"`
	CreatedAt   *string `json:"created_at"`
	UpdatedAt   *string `json:"updated_at"`
}

// FeedbackParams are the parameters of Orders().Feedback; nil / "" fields keep their values.
type FeedbackParams struct {
	// Rating true — good, false — bad.
	Rating *bool
	// Review is 4–255 characters.
	Review string
}

// Feedback is the feedback of an order.
type Feedback struct {
	ID        int64   `json:"id"`
	OrderID   int64   `json:"order_id"`
	Rating    *bool   `json:"rating"`
	Review    *string `json:"review"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

// ----- account -----

// Payment is the money balance record. Amounts are JSON numbers here (the API's exception), kept as
// json.Number so no precision is lost.
type Payment struct {
	ID        int64       `json:"id"`
	IDUser    int64       `json:"id_user"`
	Spent     json.Number `json:"spent"`
	IncomeUSD json.Number `json:"income_usd"`
	IncomeNow json.Number `json:"income_now"`
	CreatedAt *string     `json:"created_at"`
	UpdatedAt *string     `json:"updated_at"`
	Balance   json.Number `json:"balance"`
}

// Bonus is the bonus balance record.
type Bonus struct {
	ID        int64   `json:"id"`
	UserID    int64   `json:"user_id"`
	Balance   string  `json:"balance"`
	CreatedAt *string `json:"created_at"`
	UpdatedAt *string `json:"updated_at"`
}

// Balances are the money and bonus balances.
type Balances struct {
	// Payment is nil if the user has no balance record.
	Payment *Payment `json:"payment"`
	// Bonus is nil until the first bonus.
	Bonus *Bonus `json:"bonus"`
}

// BalanceCheck is whether the balances cover a purchase, and how it would be paid. Amounts are decimal strings.
type BalanceCheck struct {
	Enough       bool   `json:"enough"`
	Lack         string `json:"lack"`
	BonusUsage   string `json:"bonus_usage"`
	BonusLeft    string `json:"bonus_left"`
	BonusCredit  string `json:"bonus_credit"`
	BalanceUsage string `json:"balance_usage"`
	BalanceLeft  string `json:"balance_left"`
}

// Fee is the service fee included in catalog prices.
type Fee struct {
	// Percent of the buyer price (a number).
	Percent float64 `json:"percent"`
	// Min is the minimum fee and minimum price of one proxy.
	Min string `json:"min"`
}

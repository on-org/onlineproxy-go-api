package onlineproxy

import (
	"context"
	"net/http"
)

// OrdersAPI is the bought orders (v1/orders, v1/proxy-recoveries): client.Orders().
type OrdersAPI struct {
	c *Client
}

// List returns your orders, newest first, 15 per page. From/To filter by creation time (inclusive). The paginator
// is returned whole.
func (a *OrdersAPI) List(ctx context.Context, p OrdersListParams) (Page[BuyerOrder], error) {
	q := params(nil).add("from", p.From).add("to", p.To).int("page", p.Page)
	var out Page[BuyerOrder]
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/orders/buyer", query: q}, &out)
	return out, err
}

// Update changes rotation intervals and auto-renewal; nil fields keep their values.
func (a *OrdersAPI) Update(ctx context.Context, id int64, p UpdateOrderParams) (Order, error) {
	var out data[Order]
	path, err := pathID("v1/orders/", id, "")
	if err != nil {
		return out.Data, err
	}
	body := map[string]any{}
	if p.RotateIPFreq != nil {
		body["rotate_ip_freq"] = *p.RotateIPFreq
	}
	if p.RotateCityFreq != nil {
		body["rotate_city_freq"] = *p.RotateCityFreq
	}
	if p.ProlongOff {
		body["prolong_period"] = nil
	} else if p.ProlongPeriod != nil {
		body["prolong_period"] = *p.ProlongPeriod
	}
	err = a.c.do(ctx, request{method: http.MethodPut, path: path, body: body}, &out)
	return out.Data, err
}

// Rotate queues an IP rotation (once per 60 s per order) and returns the seconds until the next one is allowed.
func (a *OrdersAPI) Rotate(ctx context.Context, id int64) (OrderRotation, error) {
	var out OrderRotation
	path, err := pathID("v1/orders/", id, "/rotate")
	if err != nil {
		return out, err
	}
	err = a.c.do(ctx, request{method: http.MethodPost, path: path}, &out)
	return out, err
}

// Credentials returns the current connection settings of an active order (10 requests per minute per user).
func (a *OrdersAPI) Credentials(ctx context.Context, id int64) (Credentials, error) {
	var out data[Credentials]
	path, err := pathID("v1/orders/", id, "/credentials")
	if err != nil {
		return out.Data, err
	}
	err = a.c.do(ctx, request{method: http.MethodGet, path: path}, &out)
	return out.Data, err
}

// ExternalIP returns the IP address seen through the proxy (can take ~10 s).
func (a *OrdersAPI) ExternalIP(ctx context.Context, id int64) (ExternalIP, error) {
	var out ExternalIP
	path, err := pathID("v1/orders/", id, "/external-ip")
	if err != nil {
		return out, err
	}
	err = a.c.do(ctx, request{method: http.MethodGet, path: path}, &out)
	return out, err
}

// VpnConfig downloads the OpenVPN configuration: `.ovpn` (text/plain) or a zip, depending on the provider.
func (a *OrdersAPI) VpnConfig(ctx context.Context, id int64) (VpnConfig, error) {
	path, err := pathID("v1/orders/", id, "/vpn-config")
	if err != nil {
		return VpnConfig{}, err
	}
	return a.c.download(ctx, path)
}

// ChangeProtocol switches the proxy to another protocol (at most twice per order). Apply the To values of Changes.
func (a *OrdersAPI) ChangeProtocol(ctx context.Context, id int64, protocol Protocol) (ProtocolChange, error) {
	var out data[ProtocolChange]
	path, err := pathID("v1/orders/", id, "/protocol-change")
	if err != nil {
		return out.Data, err
	}
	body := map[string]Protocol{"protocol": protocol}
	err = a.c.do(ctx, request{method: http.MethodPost, path: path, body: body}, &out)
	return out.Data, err
}

// Recover queues a recovery of a non-working private proxy; replaceAllowed allows replacing the equipment or the
// proxy (the credentials change) when a reboot does not help. Poll it with Recovery.
func (a *OrdersAPI) Recover(ctx context.Context, id int64, replaceAllowed bool) (ProxyRecovery, error) {
	var out data[ProxyRecovery]
	path, err := pathID("v1/orders/", id, "/recover")
	if err != nil {
		return out.Data, err
	}
	body := map[string]bool{"replace_allowed": replaceAllowed}
	err = a.c.do(ctx, request{method: http.MethodPost, path: path, body: body}, &out)
	return out.Data, err
}

// Recovery returns a recovery; poll until Status is not nil.
func (a *OrdersAPI) Recovery(ctx context.Context, recoveryID int64) (ProxyRecovery, error) {
	var out data[ProxyRecovery]
	path, err := pathID("v1/proxy-recoveries/", recoveryID, "")
	if err != nil {
		return out.Data, err
	}
	err = a.c.do(ctx, request{method: http.MethodGet, path: path}, &out)
	return out.Data, err
}

// Feedback creates the order feedback, or updates it (omitted fields keep their values).
func (a *OrdersAPI) Feedback(ctx context.Context, id int64, p FeedbackParams) (Feedback, error) {
	var out data[Feedback]
	path, err := pathID("v1/orders/", id, "/feedback")
	if err != nil {
		return out.Data, err
	}
	body := struct {
		Rating *bool  `json:"rating,omitempty"`
		Review string `json:"review,omitempty"`
	}{p.Rating, p.Review}
	err = a.c.do(ctx, request{method: http.MethodPost, path: path, body: body}, &out)
	return out.Data, err
}

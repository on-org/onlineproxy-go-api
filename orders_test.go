package onlineproxy_test

// client.Orders() through a fake transport with the captures as answers.

import (
	"net/http"
	"strings"
	"testing"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

const recovery = `{"id":7,"order_id":3122,"replace_allowed":false,"state":"new","precheck":null,"reboot":null,"postcheck":null,"replace":null,"replace_changes":null,"status":null,"ticket_id":null,"available_in":0,"created_at":"2026-12-07T11:59:44.000000Z","updated_at":"2026-12-07T11:59:44.000000Z"}`

func TestOrdersListReturnsTheWholePaginator(t *testing.T) {
	body := fixture(t, "get_api_v1_orders_buyer_200")
	c, f := fakeClient(t, []reply{ok(body), ok(body)})
	page, err := c.Orders().List(ctx, onlineproxy.OrdersListParams{})
	must(t, err)
	eq(t, page, decodeAs[onlineproxy.Page[onlineproxy.BuyerOrder]](t, body))
	first := page.Data[0]
	eq(t, [4]any{first.ID, first.Proxy, first.Cashback, *first.Bonus}, [4]any{int64(3122), onlineproxy.OrderProxy{ID: 17836}, (*onlineproxy.Cashback)(nil), "0.50"})
	eq(t, page.Links.Next, (*string)(nil))
	eq(t, [2]any{page.Meta.PerPage, *page.Meta.From}, [2]any{15, 1})
	eq(t, f.calls[0].path, "v1/orders/buyer")
	_, err = c.Orders().List(ctx, onlineproxy.OrdersListParams{From: "2026-12-01T00:00:00Z", To: "2026-12-31T00:00:00Z", Page: 2})
	must(t, err)
	eq(t, [2][][2]string{f.calls[0].query, f.calls[1].query}, [2][][2]string{{}, q("from", "2026-12-01T00:00:00Z", "to", "2026-12-31T00:00:00Z", "page", "2")})
}

func TestOrdersUpdateProlongOffSendsNull(t *testing.T) {
	body := fixture(t, "put_api_v1_orders_order_flow_200")
	c, f := fakeClient(t, []reply{ok(body), ok(body)})
	got, err := c.Orders().Update(ctx, 3122, onlineproxy.UpdateOrderParams{RotateIPFreq: onlineproxy.Ptr(5), RotateCityFreq: onlineproxy.Ptr(0), ProlongPeriod: onlineproxy.Ptr(7)})
	must(t, err)
	eq(t, got, decodeAs[struct{ Data onlineproxy.Order }](t, body).Data)
	eq(t, [2]string{f.calls[0].method, f.calls[0].path}, [2]string{"PUT", "v1/orders/3122"})
	jsonEq(t, f.calls[0].body, `{"rotate_ip_freq":5,"rotate_city_freq":0,"prolong_period":7}`)
	_, err = c.Orders().Update(ctx, 3122, onlineproxy.UpdateOrderParams{ProlongOff: true})
	must(t, err)
	jsonEq(t, f.calls[1].body, `{"prolong_period":null}`)
}

func TestOrdersRotate(t *testing.T) {
	c, f := fakeClient(t, []reply{{status: 202, body: fixture(t, "post_api_v1_orders_order_rotate_flow_202")}})
	got, err := c.Orders().Rotate(ctx, 3122)
	must(t, err)
	eq(t, got, onlineproxy.OrderRotation{RotateIPAvailableIn: 60})
	eq(t, [2]string{f.last().method, f.last().path}, [2]string{"POST", "v1/orders/3122/rotate"})
}

func TestOrdersCredentials(t *testing.T) {
	c, f := fakeClient(t, []reply{
		ok(fixture(t, "get_api_v1_orders_order_credentials_flow_200")),
		{status: 404, body: fixture(t, "get_api_v1_orders_order_credentials_404")},
	})
	got, err := c.Orders().Credentials(ctx, 3122)
	must(t, err)
	eq(t, got, onlineproxy.Credentials{Protocol: "socks5", Host: "192.0.2.10", Port: 28630, Login: "user123", Password: "pass123"})
	eq(t, f.calls[0].path, "v1/orders/3122/credentials")
	_, err = c.Orders().Credentials(ctx, 1)
	_ = as[*onlineproxy.NotFoundError](t, err)
}

func TestOrdersExternalIP(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(`{"ip":"203.0.113.10"}`)})
	got, err := c.Orders().ExternalIP(ctx, 3122)
	must(t, err)
	eq(t, got, onlineproxy.ExternalIP{IP: "203.0.113.10"})
	eq(t, f.last().path, "v1/orders/3122/external-ip")
}

func TestOrdersVpnConfigTextFile(t *testing.T) {
	c, f := fakeClient(t, []reply{{
		body:   "client\ndev tun\n",
		header: http.Header{"Content-Type": {"text/plain; charset=UTF-8"}, "Content-Disposition": {`attachment; filename="config.ovpn"`}},
	}})
	got, err := c.Orders().VpnConfig(ctx, 3122)
	must(t, err)
	eq(t, f.last().path, "v1/orders/3122/vpn-config")
	eq(t, f.last().header.Get("Accept"), "application/json")
	eq(t, got, onlineproxy.VpnConfig{ContentType: "text/plain", Filename: "config.ovpn", Bytes: []byte("client\ndev tun\n")})
}

func TestOrdersVpnConfigZipByteForByteAndJSONError(t *testing.T) {
	zip := []byte{0x50, 0x4b, 0x03, 0x04, 0xff, 0x00}
	c, _ := fakeClient(t, []reply{
		{body: string(zip), header: http.Header{"Content-Type": {"application/zip"}, "Content-Disposition": {`attachment; filename="ovpn-config.zip"`}}},
		{status: 404, body: fixture(t, "get_api_v1_orders_order_vpn-config_404")},
	})
	got, err := c.Orders().VpnConfig(ctx, 1)
	must(t, err)
	eq(t, got, onlineproxy.VpnConfig{ContentType: "application/zip", Filename: "ovpn-config.zip", Bytes: zip})
	_, err = c.Orders().VpnConfig(ctx, 2)
	eq(t, as[*onlineproxy.NotFoundError](t, err).Message, "Order not found.")
}

func TestOrdersChangeProtocol(t *testing.T) {
	change := `{"id":1,"order_id":3122,"changes":{"protocol":{"from":"socks5","to":"http"}},"created_at":"x","updated_at":"x"}`
	c, f := fakeClient(t, []reply{{status: 201, body: `{"data":` + change + `}`}})
	got, err := c.Orders().ChangeProtocol(ctx, 3122, onlineproxy.HTTP)
	must(t, err)
	eq(t, got, decodeAs[onlineproxy.ProtocolChange](t, change))
	eq(t, *got.Changes.Protocol, onlineproxy.Change[onlineproxy.Protocol]{From: "socks5", To: "http"})
	eq(t, got.Changes.Port, (*onlineproxy.Change[int])(nil))
	eq(t, f.last().path, "v1/orders/3122/protocol-change")
	jsonEq(t, f.last().body, `{"protocol":"http"}`)
}

func TestOrdersRecover(t *testing.T) {
	c, f := fakeClient(t, []reply{{status: 201, body: `{"data":` + recovery + `}`}})
	got, err := c.Orders().Recover(ctx, 3122, false)
	must(t, err)
	eq(t, got, decodeAs[onlineproxy.ProxyRecovery](t, recovery))
	eq(t, [2]any{got.Status, got.ReplaceChanges}, [2]any{(*string)(nil), (*onlineproxy.ReplaceChanges)(nil)})
	eq(t, f.last().path, "v1/orders/3122/recover")
	jsonEq(t, f.last().body, `{"replace_allowed":false}`)
}

func TestOrdersRecoveryReplaceChangesEmptyListOrObject(t *testing.T) {
	empty := strings.Replace(recovery, `"replace_changes":null`, `"replace_changes":[]`, 1)
	changed := strings.Replace(recovery, `"replace_changes":null`, `"replace_changes":{"port":{"from":1,"to":2}}`, 1)
	c, f := fakeClient(t, []reply{ok(`{"data":` + empty + `}`), ok(`{"data":` + changed + `}`)})
	got, err := c.Orders().Recovery(ctx, 7)
	must(t, err)
	eq(t, got.ReplaceChanges, &onlineproxy.ReplaceChanges{})
	eq(t, [2]string{f.calls[0].method, f.calls[0].path}, [2]string{"GET", "v1/proxy-recoveries/7"})
	got, err = c.Orders().Recovery(ctx, 7)
	must(t, err)
	eq(t, *got.ReplaceChanges.Port, onlineproxy.Change[int]{From: 1, To: 2})
}

func TestOrdersFeedback(t *testing.T) {
	fb := `{"id":1,"order_id":3122,"rating":true,"review":"Works fine","created_at":"x","updated_at":"x"}`
	c, f := fakeClient(t, []reply{
		{status: 201, body: `{"data":` + fb + `}`},
		{status: 422, body: fixture(t, "post_api_v1_orders_order_feedback_flow_422")},
	})
	got, err := c.Orders().Feedback(ctx, 3122, onlineproxy.FeedbackParams{Rating: onlineproxy.Ptr(true), Review: "Works fine"})
	must(t, err)
	eq(t, got, decodeAs[onlineproxy.Feedback](t, fb))
	eq(t, f.calls[0].path, "v1/orders/3122/feedback")
	jsonEq(t, f.calls[0].body, `{"rating":true,"review":"Works fine"}`)
	_, err = c.Orders().Feedback(ctx, 3122, onlineproxy.FeedbackParams{})
	eq(t, as[*onlineproxy.ValidationError](t, err).Errors, map[string][]string{"rating": {"The rating field must be true or false."}})
	jsonEq(t, f.calls[1].body, `{}`)
}

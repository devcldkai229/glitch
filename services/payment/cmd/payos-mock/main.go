// Command payos-mock is a LOCAL DEVELOPMENT stand-in for PayOS (GL-ADR-028,
// moved to the Payment Service by GL-ADR-058). It speaks the same API
// (POST/GET /v2/payment-requests, POST …/{orderCode}/cancel, checksum
// signatures, signed webhooks), so the real adapter is exercised end to end
// without merchant keys. It serves a checkout page with "pay" / "cancel"
// buttons instead of a bank transfer. It only binds to loopback.
//
// Mock-only extras:
//   - POST …/{orderCode}/refunds: PayOS has no public refund API; the
//     Payment Service's simulated refunds land here (idempotent on refundId).
//   - GET/POST /_mock/faults: fault injection for resilience tests (a down
//     or slow provider, a create that times out but still makes the link,
//     duplicate webhooks, a webhook with another amount, failing refunds).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/payos"
	"github.com/google/uuid"
)

type link struct {
	ID          string
	OrderCode   int64
	Amount      int64
	Description string
	ReturnURL   string
	CancelURL   string
	Status      string
	ExpiresAt   time.Time
	CreatedAt   time.Time
	Refunds     map[string]int64
}

// faults are switched on through /_mock/faults (resilience tests).
type faults struct {
	Down          bool  `json:"down"`           // every /v2 call answers 503
	HangMS        int   `json:"hang_ms"`        // every /v2 call waits this long first
	CreateHangMS  int   `json:"create_hang_ms"` // create waits, then still makes the link
	WebhookDupes  int   `json:"webhook_dupes"`  // extra copies of each webhook
	WebhookAmount int64 `json:"webhook_amount"` // ≠ 0: webhooks report this amount (signed)
	WebhookOff    bool  `json:"webhook_off"`    // pay without notifying (polling only)
	RefundFail    bool  `json:"refund_fail"`    // refunds answer 503
	CancelFail    bool  `json:"cancel_fail"`    // cancels answer 503
}

type server struct {
	clientID, apiKey, checksum, base string
	webhooks                         []string
	mu                               sync.Mutex
	byID                             map[string]*link
	byCode                           map[int64]*link
	f                                faults
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "payment", "payos-mock")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	addr := env("PAYOS_MOCK_ADDR", "127.0.0.1:8099")
	host, _, err := net.SplitHostPort(addr)
	if err != nil || (host != "127.0.0.1" && host != "localhost" && host != "::1") {
		log.Fatalf("payos-mock: refusing to bind %q (loopback only, development tool)", addr)
	}
	s := &server{
		clientID: os.Getenv("PAYOS_CLIENT_ID"), apiKey: os.Getenv("PAYOS_API_KEY"), checksum: os.Getenv("PAYOS_CHECKSUM_KEY"),
		base: "http://" + addr, byID: map[string]*link{}, byCode: map[int64]*link{},
	}
	// Webhooks go to the Payment Service (GL-ADR-058); a comma-separated
	// list notifies several receivers.
	for _, u := range strings.Split(env("PAYOS_MOCK_WEBHOOK_URL", "http://127.0.0.1:8096/v1/webhooks/payos"), ",") {
		if u = strings.TrimSpace(u); u != "" {
			s.webhooks = append(s.webhooks, u)
		}
	}
	if s.clientID == "" || s.apiKey == "" || len(s.checksum) < 16 {
		log.Fatal("payos-mock: PAYOS_CLIENT_ID, PAYOS_API_KEY and PAYOS_CHECKSUM_KEY are required")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/payment-requests", s.create)
	mux.HandleFunc("GET /v2/payment-requests/{code}", s.get)
	mux.HandleFunc("POST /v2/payment-requests/{code}/cancel", s.cancel)
	mux.HandleFunc("POST /v2/payment-requests/{code}/refunds", s.refund)
	mux.HandleFunc("GET /_mock/faults", s.getFaults)
	mux.HandleFunc("POST /_mock/faults", s.setFaults)
	mux.HandleFunc("GET /checkout/{id}", s.page)
	mux.HandleFunc("POST /checkout/{id}/{action}", s.finish)
	log.Printf("payos-mock listening on %s (webhooks → %s)", addr, strings.Join(s.webhooks, ", "))
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func (s *server) reply(w http.ResponseWriter, status int, code, desc string, data map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	out := map[string]any{"code": code, "desc": desc, "data": data}
	if data != nil {
		out["signature"] = payos.Sign(s.checksum, payos.DataSignatureData(data))
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (s *server) authorized(r *http.Request) bool {
	return r.Header.Get("x-client-id") == s.clientID && r.Header.Get("x-api-key") == s.apiKey
}

// gate applies the provider-wide faults; false when the call is answered.
func (s *server) gate(w http.ResponseWriter) bool {
	s.mu.Lock()
	f := s.f
	s.mu.Unlock()
	if f.HangMS > 0 {
		time.Sleep(time.Duration(f.HangMS) * time.Millisecond)
	}
	if f.Down {
		http.Error(w, "mock: provider down", http.StatusServiceUnavailable)
		return false
	}
	return true
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	if !s.gate(w) {
		return
	}
	if !s.authorized(r) {
		s.reply(w, http.StatusUnauthorized, "401", "unauthorized", nil)
		return
	}
	var in struct {
		OrderCode   int64  `json:"orderCode"`
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
		CancelURL   string `json:"cancelUrl"`
		ReturnURL   string `json:"returnUrl"`
		ExpiredAt   int64  `json:"expiredAt"`
		Signature   string `json:"signature"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		s.reply(w, http.StatusOK, "20", "invalid body", nil)
		return
	}
	want := payos.Sign(s.checksum, payos.RequestSignatureData(in.Amount, in.CancelURL, in.Description, in.OrderCode, in.ReturnURL))
	if in.Signature != want {
		s.reply(w, http.StatusOK, "201", "signature mismatch", nil)
		return
	}
	if in.Amount <= 0 || len(in.Description) > 25 || in.OrderCode <= 0 {
		s.reply(w, http.StatusOK, "20", "invalid request", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, dup := s.byCode[in.OrderCode]; dup {
		s.reply(w, http.StatusOK, "231", "order code already exists", nil)
		return
	}
	l := &link{ID: strings.ReplaceAll(uuid.NewString(), "-", ""), OrderCode: in.OrderCode, Amount: in.Amount,
		Description: in.Description, ReturnURL: in.ReturnURL, CancelURL: in.CancelURL, Status: "PENDING",
		ExpiresAt: time.Unix(in.ExpiredAt, 0), CreatedAt: time.Now()}
	if in.ExpiredAt == 0 {
		l.ExpiresAt = time.Now().Add(15 * time.Minute)
	}
	s.byID[l.ID], s.byCode[l.OrderCode] = l, l
	if hang := s.f.CreateHangMS; hang > 0 {
		// The link exists, but the answer comes too late (unknown outcome).
		s.mu.Unlock()
		time.Sleep(time.Duration(hang) * time.Millisecond)
		s.mu.Lock()
	}
	s.reply(w, http.StatusOK, "00", "success", map[string]any{
		"bin": "970422", "accountNumber": "0000000000", "accountName": "GLITCH MOCK",
		"amount": l.Amount, "description": l.Description, "orderCode": l.OrderCode, "currency": "VND",
		"paymentLinkId": l.ID, "status": l.Status, "checkoutUrl": s.base + "/checkout/" + l.ID,
		"qrCode": "MOCK-VIETQR-" + strconv.FormatInt(l.OrderCode, 10),
	})
}

func (s *server) current(l *link) string {
	if l.Status == "PENDING" && time.Now().After(l.ExpiresAt) {
		l.Status = "EXPIRED"
	}
	return l.Status
}

func (s *server) get(w http.ResponseWriter, r *http.Request) {
	if !s.gate(w) {
		return
	}
	if !s.authorized(r) {
		s.reply(w, http.StatusUnauthorized, "401", "unauthorized", nil)
		return
	}
	code, _ := strconv.ParseInt(r.PathValue("code"), 10, 64)
	s.mu.Lock()
	l, ok := s.byCode[code]
	var status string
	if ok {
		status = s.current(l)
	}
	s.mu.Unlock()
	if !ok {
		s.reply(w, http.StatusOK, "101", "payment request not found", nil)
		return
	}
	s.reply(w, http.StatusOK, "00", "success", map[string]any{
		"id": l.ID, "orderCode": l.OrderCode, "amount": l.Amount, "status": status,
		"createdAt": l.CreatedAt.Format(time.RFC3339),
	})
}

var page = template.Must(template.New("p").Parse(`<!doctype html><html lang="vi"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>PayOS mock checkout</title>
<style>body{font-family:system-ui,sans-serif;background:#f4f6fb;margin:0;display:grid;place-items:center;min-height:100vh}
.c{background:#fff;border-radius:16px;padding:28px;max-width:360px;width:calc(100% - 32px);box-shadow:0 10px 30px #0001}
h1{font-size:18px;margin:0 0 4px}.m{color:#667;font-size:13px}.a{font-size:28px;font-weight:700;margin:16px 0}
.q{border:2px dashed #ccd;border-radius:12px;padding:24px;text-align:center;color:#556;font-size:12px;margin-bottom:16px}
button{width:100%;padding:12px;border-radius:10px;border:0;font-size:15px;margin-top:8px;cursor:pointer}
.p{background:#16a34a;color:#fff}.x{background:#eef;color:#333}.s{margin-top:12px;font-size:13px}</style></head>
<body><div class="c"><h1>PayOS · môi trường thử (mock)</h1><div class="m">{{.Description}} · mã đơn {{.OrderCode}}</div>
<div class="a">{{.AmountText}} ₫</div><div class="q">VietQR mô phỏng<br><b>MOCK-VIETQR-{{.OrderCode}}</b></div>
{{if eq .Status "PENDING"}}<form method="post" action="/checkout/{{.ID}}/pay"><button class="p">Giả lập chuyển khoản thành công</button></form>
<form method="post" action="/checkout/{{.ID}}/cancel"><button class="x">Huỷ thanh toán</button></form>
{{else}}<div class="s">Trạng thái: <b>{{.Status}}</b></div>{{end}}</div></body></html>`))

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	l, ok := s.byID[r.PathValue("id")]
	var status string
	if ok {
		status = s.current(l)
	}
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = page.Execute(w, map[string]any{"ID": l.ID, "OrderCode": l.OrderCode, "Description": l.Description,
		"AmountText": groupThousands(l.Amount), "Status": status})
}

func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (s *server) finish(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	s.mu.Lock()
	l, ok := s.byID[r.PathValue("id")]
	if !ok || s.current(l) != "PENDING" || (action != "pay" && action != "cancel") {
		s.mu.Unlock()
		http.Error(w, "link is not pending", http.StatusConflict)
		return
	}
	target := l.ReturnURL
	if action == "pay" {
		l.Status = "PAID"
	} else {
		l.Status = "CANCELLED"
		target = l.CancelURL
	}
	snapshot := *l
	f := s.f
	s.mu.Unlock()
	if action == "pay" && !f.WebhookOff {
		if f.WebhookAmount != 0 {
			snapshot.Amount = f.WebhookAmount
		}
		for i := 0; i <= f.WebhookDupes; i++ {
			s.sendWebhook(snapshot)
		}
	}
	q := url.Values{"code": {"00"}, "id": {snapshot.ID}, "cancel": {strconv.FormatBool(action == "cancel")},
		"status": {snapshot.Status}, "orderCode": {strconv.FormatInt(snapshot.OrderCode, 10)}}
	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}
	http.Redirect(w, r, target+sep+q.Encode(), http.StatusSeeOther)
}

// sendWebhook posts a PayOS-shaped, signed notification (best effort: the
// service also polls the link status when the payer returns).
func (s *server) sendWebhook(l link) {
	data := map[string]any{
		"orderCode": l.OrderCode, "amount": l.Amount, "description": l.Description,
		"accountNumber": "0000000000", "reference": "MOCK" + strconv.FormatInt(l.OrderCode, 10),
		"transactionDateTime": time.Now().Format("2006-01-02 15:04:05"), "currency": "VND",
		"paymentLinkId": l.ID, "code": "00", "desc": "success",
		"counterAccountBankId": "", "counterAccountBankName": "", "counterAccountName": "",
		"counterAccountNumber": "", "virtualAccountName": "", "virtualAccountNumber": "",
	}
	// Sign exactly what the receiver will parse (numbers as JSON numbers).
	raw, _ := json.Marshal(data)
	var parsed map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&parsed)
	body, _ := json.Marshal(map[string]any{"code": "00", "desc": "success", "success": true, "data": data,
		"signature": payos.Sign(s.checksum, payos.DataSignatureData(parsed))})
	for _, target := range s.webhooks {
		resp, err := (&http.Client{Timeout: 5 * time.Second}).Post(target, "application/json", bytes.NewReader(body))
		if err != nil {
			log.Printf("payos-mock: webhook → %s: %v", target, err)
			continue
		}
		_ = resp.Body.Close()
		log.Printf("payos-mock: webhook order %d → %s: %s", l.OrderCode, target, fmt.Sprint(resp.StatusCode))
	}
}

func (s *server) linkOf(w http.ResponseWriter, r *http.Request) (*link, bool) {
	if !s.gate(w) {
		return nil, false
	}
	if !s.authorized(r) {
		s.reply(w, http.StatusUnauthorized, "401", "unauthorized", nil)
		return nil, false
	}
	code, _ := strconv.ParseInt(r.PathValue("code"), 10, 64)
	s.mu.Lock()
	l, ok := s.byCode[code]
	s.mu.Unlock()
	if !ok {
		s.reply(w, http.StatusOK, "101", "payment request not found", nil)
		return nil, false
	}
	return l, true
}

// cancel stops a PENDING link (idempotent; a paid link cannot be cancelled).
func (s *server) cancel(w http.ResponseWriter, r *http.Request) {
	l, ok := s.linkOf(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f.CancelFail {
		http.Error(w, "mock: cancel failing", http.StatusServiceUnavailable)
		return
	}
	switch s.current(l) {
	case "PENDING":
		l.Status = "CANCELLED"
	case "PAID":
		s.reply(w, http.StatusOK, "20", "payment request already paid", nil)
		return
	}
	s.reply(w, http.StatusOK, "00", "success", map[string]any{"orderCode": l.OrderCode, "status": l.Status})
}

// refund returns a paid link's money (mock only; idempotent on refundId).
func (s *server) refund(w http.ResponseWriter, r *http.Request) {
	l, ok := s.linkOf(w, r)
	if !ok {
		return
	}
	var in struct {
		RefundID string `json:"refundId"`
		Amount   int64  `json:"amount"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil || in.RefundID == "" {
		s.reply(w, http.StatusOK, "20", "invalid body", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f.RefundFail {
		http.Error(w, "mock: refunds failing", http.StatusServiceUnavailable)
		return
	}
	if l.Status != "PAID" || in.Amount <= 0 || in.Amount > l.Amount {
		s.reply(w, http.StatusOK, "20", "nothing to refund", nil)
		return
	}
	if l.Refunds == nil {
		l.Refunds = map[string]int64{}
	}
	l.Refunds[in.RefundID] = in.Amount
	s.reply(w, http.StatusOK, "00", "success", map[string]any{"refundId": in.RefundID, "orderCode": l.OrderCode, "amount": in.Amount})
}

func (s *server) getFaults(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.f)
}

// setFaults replaces the fault switches ({} clears them).
func (s *server) setFaults(w http.ResponseWriter, r *http.Request) {
	var f faults
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&f); err != nil {
		http.Error(w, "invalid faults", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.f = f
	s.mu.Unlock()
	log.Printf("payos-mock: faults %+v", f)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(f)
}

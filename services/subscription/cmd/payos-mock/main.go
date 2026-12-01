// Command payos-mock is a LOCAL DEVELOPMENT stand-in for PayOS (GL-ADR-028).
// It speaks the same API (POST/GET /v2/payment-requests, checksum
// signatures, signed webhooks), so the real adapter is exercised end to end
// without merchant keys. It serves a checkout page with "pay" / "cancel"
// buttons instead of a bank transfer. It only binds to loopback.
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

	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/payos"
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
}

type server struct {
	clientID, apiKey, checksum, webhook, base string
	mu                                        sync.Mutex
	byID                                      map[string]*link
	byCode                                    map[int64]*link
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
	flushObs := obs.Setup(obsCtx, "subscription", "payos-mock")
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
		webhook: env("PAYOS_MOCK_WEBHOOK_URL", "http://127.0.0.1:8086/v1/webhooks/payos"),
		base:    "http://" + addr, byID: map[string]*link{}, byCode: map[int64]*link{},
	}
	if s.clientID == "" || s.apiKey == "" || len(s.checksum) < 16 {
		log.Fatal("payos-mock: PAYOS_CLIENT_ID, PAYOS_API_KEY and PAYOS_CHECKSUM_KEY are required")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/payment-requests", s.create)
	mux.HandleFunc("GET /v2/payment-requests/{code}", s.get)
	mux.HandleFunc("GET /checkout/{id}", s.page)
	mux.HandleFunc("POST /checkout/{id}/{action}", s.finish)
	log.Printf("payos-mock listening on %s (webhooks → %s)", addr, s.webhook)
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

func (s *server) create(w http.ResponseWriter, r *http.Request) {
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
	s.mu.Unlock()
	if action == "pay" {
		s.sendWebhook(snapshot)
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
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Post(s.webhook, "application/json", bytes.NewReader(body))
	if err != nil {
		log.Printf("payos-mock: webhook: %v", err)
		return
	}
	_ = resp.Body.Close()
	log.Printf("payos-mock: webhook order %d → %s", l.OrderCode, fmt.Sprint(resp.StatusCode))
}

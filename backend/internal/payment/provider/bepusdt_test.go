package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	bepusdtclient "github.com/hematomaleap/bepusdt-go"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

const bepusdtTestToken = "test-token"

func newBEpusdtTestProvider(t *testing.T, serverURL string, extra map[string]string) *BEpusdt {
	t.Helper()
	config := map[string]string{
		"apiBase":   serverURL,
		"apiToken":  bepusdtTestToken,
		"notifyUrl": "https://sub2api.example/api/v1/payment/webhook/bepusdt",
		"returnUrl": "https://sub2api.example/payment/result",
		"currency":  "CNY",
	}
	for key, value := range extra {
		config[key] = value
	}
	provider, err := NewBEpusdt("test", config)
	require.NoError(t, err)
	return provider
}

func decodeBEpusdtTestPayload(t *testing.T, req *http.Request) map[string]any {
	t.Helper()
	defer req.Body.Close()
	var payload map[string]any
	require.NoError(t, json.NewDecoder(req.Body).Decode(&payload))
	return payload
}

func TestBEpusdtCreatePaymentUsesHostedCashier(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, bepusdtclient.CreateOrderPath, req.URL.Path)
		payload := decodeBEpusdtTestPayload(t, req)
		require.Equal(t, bepusdtclient.Sign(payload, bepusdtTestToken), payload["signature"])
		require.Equal(t, "USDT,USDC", payload["currencies"])
		require.Equal(t, "USD", payload["fiat"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"status_code":200,"message":"success","data":{"trade_id":"trade-1","payment_url":"https://pay.example/trade-1"}}`)
	}))
	defer server.Close()

	provider := newBEpusdtTestProvider(t, server.URL, map[string]string{"currency": "USD", "currencies": "USDT,USDC"})
	response, err := provider.CreatePayment(context.Background(), payment.CreatePaymentRequest{
		OrderID: "order-1", Amount: "28.88", Subject: "Recharge",
	})
	require.NoError(t, err)
	require.Equal(t, "trade-1", response.TradeNo)
	require.Equal(t, "https://pay.example/trade-1", response.PayURL)
	require.Equal(t, "USD", response.Currency)
}

func TestBEpusdtCreatePaymentUsesFixedTradeType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, bepusdtclient.CreateTransactionPath, req.URL.Path)
		payload := decodeBEpusdtTestPayload(t, req)
		require.Equal(t, "usdt.trc20", payload["trade_type"])
		require.NotContains(t, payload, "currencies")
		_, _ = fmt.Fprint(w, `{"status_code":200,"message":"success","data":{"trade_id":"trade-2","payment_url":"https://pay.example/trade-2"}}`)
	}))
	defer server.Close()

	provider := newBEpusdtTestProvider(t, server.URL, map[string]string{"tradeType": "usdt.trc20", "currencies": "USDC"})
	response, err := provider.CreatePayment(context.Background(), payment.CreatePaymentRequest{OrderID: "order-2", Amount: "10.00"})
	require.NoError(t, err)
	require.Equal(t, "trade-2", response.TradeNo)
}

func TestBEpusdtQueryAndCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		payload := decodeBEpusdtTestPayload(t, req)
		switch req.URL.Path {
		case bepusdtclient.OrderInfoPath:
			require.Equal(t, "trade-3", payload["trade_id"])
			_, _ = fmt.Fprint(w, `{"status_code":200,"message":"success","data":{"trade_id":"trade-3","order_id":"order-3","status":2,"money":"18.50","fiat":"CNY"}}`)
		case bepusdtclient.CancelTransactionPath:
			require.Equal(t, bepusdtclient.Sign(payload, bepusdtTestToken), payload["signature"])
			_, _ = fmt.Fprint(w, `{"status_code":200,"message":"success","data":{"trade_id":"trade-3"}}`)
		default:
			t.Fatalf("unexpected path %s", req.URL.Path)
		}
	}))
	defer server.Close()

	provider := newBEpusdtTestProvider(t, server.URL, nil)
	query, err := provider.QueryOrder(context.Background(), "trade-3")
	require.NoError(t, err)
	require.Equal(t, payment.ProviderStatusPaid, query.Status)
	require.Equal(t, 18.5, query.Amount)
	require.NoError(t, provider.CancelPayment(context.Background(), "trade-3"))
}

func TestBEpusdtVerifyNotification(t *testing.T) {
	provider := newBEpusdtTestProvider(t, "https://bepusdt.example", nil)
	payload := map[string]any{
		"trade_id": "trade-4", "order_id": "order-4", "amount": float64(28),
		"actual_amount": "4.25", "token": "T-address", "block_transaction_id": "hash-4", "status": float64(2),
	}
	payload["signature"] = bepusdtclient.Sign(payload, bepusdtTestToken)
	body, err := json.Marshal(payload)
	require.NoError(t, err)

	notification, err := provider.VerifyNotification(context.Background(), string(body), nil)
	require.NoError(t, err)
	require.Equal(t, payment.ProviderStatusSuccess, notification.Status)
	require.Equal(t, "order-4", notification.OrderID)
	require.Equal(t, "trade-4", notification.TradeNo)
	require.Equal(t, 28.0, notification.Amount)
	require.Equal(t, "hash-4", notification.Metadata["block_transaction_id"])

	payload["signature"] = "invalid"
	body, _ = json.Marshal(payload)
	_, err = provider.VerifyNotification(context.Background(), string(body), nil)
	require.ErrorContains(t, err, "signature mismatch")
}

func TestNewBEpusdtValidatesConfig(t *testing.T) {
	_, err := NewBEpusdt("test", map[string]string{})
	require.ErrorContains(t, err, "apiBase")

	_, err = NewBEpusdt("test", map[string]string{
		"apiBase": "https://bepusdt.example", "apiToken": "token",
		"notifyUrl": "https://sub2api.example/notify", "returnUrl": "https://sub2api.example/return",
		"currency": "AUD",
	})
	require.ErrorContains(t, err, "unsupported fiat currency")
}

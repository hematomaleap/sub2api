package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	bepusdtclient "github.com/hematomaleap/bepusdt-go"
	"github.com/Wei-Shaw/sub2api/internal/payment"
)

// BEpusdt is the thin Sub2API adapter around the standalone BEpusdt client module.
type BEpusdt struct {
	instanceID string
	config     map[string]string
	client     *bepusdtclient.Client
}

// NewBEpusdt creates a provider. Required config keys: apiBase, apiToken,
// notifyUrl and returnUrl. Optional: currency, tradeType, currencies, timeout.
func NewBEpusdt(instanceID string, config map[string]string) (*BEpusdt, error) {
	for _, key := range []string{"apiBase", "apiToken", "notifyUrl", "returnUrl"} {
		if strings.TrimSpace(config[key]) == "" {
			return nil, fmt.Errorf("bepusdt config missing required key: %s", key)
		}
	}
	currency, err := normalizeBEpusdtCurrency(config["currency"])
	if err != nil {
		return nil, fmt.Errorf("bepusdt config currency: %w", err)
	}
	cfg := cloneStringMap(config)
	cfg["currency"] = currency
	if raw := strings.TrimSpace(cfg["timeout"]); raw != "" {
		seconds, parseErr := strconv.Atoi(raw)
		if parseErr != nil || seconds < 180 {
			return nil, fmt.Errorf("bepusdt config timeout must be an integer of at least 180 seconds")
		}
	}
	client, err := bepusdtclient.New(bepusdtclient.Config{BaseURL: cfg["apiBase"], Token: cfg["apiToken"]})
	if err != nil {
		return nil, fmt.Errorf("bepusdt config: %w", err)
	}
	return &BEpusdt{instanceID: instanceID, config: cfg, client: client}, nil
}

func normalizeBEpusdtCurrency(raw string) (string, error) {
	currency, err := payment.NormalizePaymentCurrency(raw)
	if err != nil {
		return "", err
	}
	switch currency {
	case "CNY", "USD", "EUR", "GBP", "JPY":
		return currency, nil
	default:
		return "", fmt.Errorf("unsupported fiat currency: %s", currency)
	}
}

func (b *BEpusdt) Name() string        { return "BEpusdt" }
func (b *BEpusdt) ProviderKey() string { return payment.TypeBEpusdt }
func (b *BEpusdt) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{payment.TypeBEpusdt}
}
func (b *BEpusdt) MerchantIdentityMetadata() map[string]string {
	return map[string]string{"api_base": b.config["apiBase"], "currency": b.config["currency"]}
}

func (b *BEpusdt) CreatePayment(ctx context.Context, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	amount, err := strconv.ParseFloat(strings.TrimSpace(req.Amount), 64)
	if err != nil || amount <= 0 {
		return nil, fmt.Errorf("bepusdt create: invalid amount %q", req.Amount)
	}
	notifyURL, returnURL := b.resolveURLs(req)
	timeout, _ := strconv.Atoi(strings.TrimSpace(b.config["timeout"]))
	result, err := b.client.Create(ctx, bepusdtclient.CreateRequest{
		OrderID: req.OrderID, Amount: amount, Fiat: b.config["currency"], Name: req.Subject,
		NotifyURL: notifyURL, RedirectURL: returnURL, TradeType: b.config["tradeType"],
		Currencies: b.config["currencies"], Timeout: timeout,
	})
	if err != nil {
		return nil, fmt.Errorf("bepusdt create: %w", err)
	}
	return &payment.CreatePaymentResponse{TradeNo: result.TradeID, PayURL: result.PaymentURL, Currency: b.config["currency"]}, nil
}

func (b *BEpusdt) resolveURLs(req payment.CreatePaymentRequest) (string, string) {
	notifyURL := strings.TrimSpace(req.NotifyURL)
	if notifyURL == "" {
		notifyURL = b.config["notifyUrl"]
	}
	returnURL := strings.TrimSpace(req.ReturnURL)
	if returnURL == "" {
		returnURL = b.config["returnUrl"]
	}
	return notifyURL, returnURL
}

func (b *BEpusdt) QueryOrder(ctx context.Context, tradeNo string) (*payment.QueryOrderResponse, error) {
	order, err := b.client.Query(ctx, tradeNo)
	if err != nil {
		return nil, fmt.Errorf("bepusdt query: %w", err)
	}
	amount, err := strconv.ParseFloat(strings.TrimSpace(order.Money), 64)
	if err != nil {
		return nil, fmt.Errorf("bepusdt query invalid money: %w", err)
	}
	return &payment.QueryOrderResponse{
		TradeNo: order.TradeID, Status: bepusdtProviderStatus(order.Status), Amount: amount,
		Metadata: map[string]string{"order_id": order.OrderID, "currency": strings.ToUpper(strings.TrimSpace(order.Fiat))},
	}, nil
}

func bepusdtProviderStatus(status int) string {
	switch status {
	case bepusdtclient.StatusSuccess:
		return payment.ProviderStatusPaid
	case bepusdtclient.StatusExpired, bepusdtclient.StatusCanceled, bepusdtclient.StatusFailed:
		return payment.ProviderStatusFailed
	default:
		return payment.ProviderStatusPending
	}
}

func (b *BEpusdt) VerifyNotification(_ context.Context, rawBody string, _ map[string]string) (*payment.PaymentNotification, error) {
	n, err := b.client.VerifyNotification([]byte(rawBody))
	if err != nil {
		return nil, fmt.Errorf("bepusdt notification: %w", err)
	}
	if strings.TrimSpace(n.TradeID) == "" || strings.TrimSpace(n.OrderID) == "" {
		return nil, fmt.Errorf("bepusdt notification missing trade_id or order_id")
	}
	if n.Status != bepusdtclient.StatusSuccess {
		return nil, nil
	}
	return &payment.PaymentNotification{
		TradeNo: n.TradeID, OrderID: n.OrderID, Amount: n.Amount,
		Status: payment.ProviderStatusSuccess, RawData: rawBody,
		Metadata: map[string]string{"block_transaction_id": n.BlockTransactionID, "currency": b.config["currency"]},
	}, nil
}

func (b *BEpusdt) Refund(context.Context, payment.RefundRequest) (*payment.RefundResponse, error) {
	return nil, fmt.Errorf("bepusdt does not support refunds")
}

func (b *BEpusdt) CancelPayment(ctx context.Context, tradeNo string) error {
	if err := b.client.Cancel(ctx, tradeNo); err != nil {
		return fmt.Errorf("bepusdt cancel: %w", err)
	}
	return nil
}

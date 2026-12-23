package calc

// DiscountInput represents a percentage (in basis points) or fixed rupiah discount.
type DiscountInput struct {
	Type          string `json:"type"`
	Value         int64  `json:"value"`
	Reason        string `json:"reason,omitempty"`
	ApprovalToken string `json:"approval_token,omitempty"`
}

type ItemInput struct {
	BasePrice           int64
	VariantPriceDelta   int64
	ModifierPriceDeltas []int64
	Qty                 int64
	Discount            *DiscountInput
}

type OrderInput struct {
	Items           []ItemInput
	OrderDiscount   *DiscountInput
	RedeemPoints    int64
	PointValueRp    int64
	ServiceEnabled  bool
	ServiceBp       int64
	TaxEnabled      bool
	PBJTBp          int64
	CashRounding    int64
	PointsPerAmount int64
	PaymentMethod   string
}

type OrderResult struct {
	LineTotals          []int64
	ItemDiscounts       []int64
	Subtotal            int64
	ItemDiscountTotal   int64
	OrderDiscount       int64
	PointsDiscount      int64
	Net                 int64
	ServiceAmount       int64
	TaxAmount           int64
	TotalBeforeRounding int64
	Rounding            int64
	Total               int64
	PointsEarned        int64
}

func RoundHalfUp(numerator, denominator int64) int64 {
	if denominator <= 0 {
		return 0
	}
	if numerator >= 0 {
		return (numerator + denominator/2) / denominator
	}
	return -((-numerator + denominator/2) / denominator)
}

func RoundCash(amount, cashRounding int64) int64 {
	if cashRounding <= 1 {
		return amount
	}
	return RoundHalfUp(amount, cashRounding) * cashRounding
}

func computeDiscount(base int64, d *DiscountInput) int64 {
	if d == nil || base <= 0 {
		return 0
	}
	var raw int64
	switch d.Type {
	case "percent":
		raw = RoundHalfUp(base*d.Value, 10000)
	case "amount":
		raw = d.Value
	default:
		return 0
	}
	if raw <= 0 {
		return 0
	}
	if raw > base {
		return base
	}
	return raw
}

// CalculateOrder computes line totals, discounts, net, service charge, PBJT,
// cash rounding, final total, and earned points using pure integer rupiah math.
func CalculateOrder(in OrderInput) OrderResult {
	res := OrderResult{
		LineTotals:    make([]int64, len(in.Items)),
		ItemDiscounts: make([]int64, len(in.Items)),
	}

	for i, item := range in.Items {
		var modSum int64
		for _, delta := range item.ModifierPriceDeltas {
			modSum += delta
		}
		unitTotal := item.BasePrice + item.VariantPriceDelta + modSum
		lineGross := unitTotal * item.Qty
		lineDisc := computeDiscount(lineGross, item.Discount)
		lineNet := lineGross - lineDisc
		res.LineTotals[i] = lineNet
		res.ItemDiscounts[i] = lineDisc
		res.Subtotal += lineNet
		res.ItemDiscountTotal += lineDisc
	}

	res.OrderDiscount = computeDiscount(res.Subtotal, in.OrderDiscount)
	afterOrderDisc := res.Subtotal - res.OrderDiscount

	rawPointsDisc := in.RedeemPoints * in.PointValueRp
	if rawPointsDisc < 0 {
		rawPointsDisc = 0
	}
	if rawPointsDisc > afterOrderDisc {
		rawPointsDisc = afterOrderDisc
	}
	res.PointsDiscount = rawPointsDisc

	res.Net = afterOrderDisc - res.PointsDiscount
	if res.Net < 0 {
		res.Net = 0
	}

	if in.ServiceEnabled {
		res.ServiceAmount = RoundHalfUp(res.Net*in.ServiceBp, 10000)
	}
	if in.TaxEnabled {
		taxBase := res.Net + res.ServiceAmount
		res.TaxAmount = RoundHalfUp(taxBase*in.PBJTBp, 10000)
	}

	res.TotalBeforeRounding = res.Net + res.ServiceAmount + res.TaxAmount
	rounded := res.TotalBeforeRounding
	if in.PaymentMethod == "cash" {
		rounded = RoundCash(res.TotalBeforeRounding, in.CashRounding)
	}
	res.Rounding = rounded - res.TotalBeforeRounding
	res.Total = rounded

	if in.PointsPerAmount > 0 {
		res.PointsEarned = res.Net / in.PointsPerAmount
	}

	return res
}

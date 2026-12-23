package calc

import "testing"

func TestCalculateOrder_BlueprintExample(t *testing.T) {
	res := CalculateOrder(OrderInput{
		Items: []ItemInput{
			{
				BasePrice:           22000,
				VariantPriceDelta:   5000,
				ModifierPriceDeltas: []int64{6000},
				Qty:                 2,
			},
			{
				BasePrice: 25000,
				Qty:       1,
			},
		},
		OrderDiscount:   &DiscountInput{Type: "percent", Value: 1000},
		ServiceEnabled:  true,
		ServiceBp:       500,
		TaxEnabled:      true,
		PBJTBp:          1000,
		CashRounding:    100,
		PointsPerAmount: 10000,
		PaymentMethod:   "cash",
	})

	if res.Subtotal != 91000 {
		t.Fatalf("subtotal: got %d, want 91000", res.Subtotal)
	}
	if res.ItemDiscountTotal != 0 {
		t.Fatalf("item_discount_total: got %d, want 0", res.ItemDiscountTotal)
	}
	if res.OrderDiscount != 9100 {
		t.Fatalf("order_discount: got %d, want 9100", res.OrderDiscount)
	}
	if res.Net != 81900 {
		t.Fatalf("net: got %d, want 81900", res.Net)
	}
	if res.ServiceAmount != 4095 {
		t.Fatalf("service_amount: got %d, want 4095", res.ServiceAmount)
	}
	if res.TaxAmount != 8600 {
		t.Fatalf("tax_amount: got %d, want 8600", res.TaxAmount)
	}
	if res.TotalBeforeRounding != 94595 {
		t.Fatalf("total_before_rounding: got %d, want 94595", res.TotalBeforeRounding)
	}
	if res.Rounding != 5 {
		t.Fatalf("rounding: got %d, want 5", res.Rounding)
	}
	if res.Total != 94600 {
		t.Fatalf("total: got %d, want 94600", res.Total)
	}
	if res.PointsEarned != 8 {
		t.Fatalf("points_earned: got %d, want 8", res.PointsEarned)
	}
}

func TestCalculateOrder_RoundingDownAndNonCash(t *testing.T) {
	// 22000 * 1 = 22000; service 5% = 1100; tax base 23100; pbjt 10% = 2310; total = 25410 -> round down to 25400 (-10)
	cash := CalculateOrder(OrderInput{
		Items:           []ItemInput{{BasePrice: 22000, Qty: 1}},
		ServiceEnabled:  true,
		ServiceBp:       500,
		TaxEnabled:      true,
		PBJTBp:          1000,
		CashRounding:    100,
		PointsPerAmount: 10000,
		PaymentMethod:   "cash",
	})
	if cash.TotalBeforeRounding != 25410 || cash.Rounding != -10 || cash.Total != 25400 {
		t.Fatalf("unexpected cash rounding: %+v", cash)
	}

	qris := CalculateOrder(OrderInput{
		Items:           []ItemInput{{BasePrice: 22000, Qty: 1}},
		ServiceEnabled:  true,
		ServiceBp:       500,
		TaxEnabled:      true,
		PBJTBp:          1000,
		CashRounding:    100,
		PointsPerAmount: 10000,
		PaymentMethod:   "qris_static",
	})
	if qris.Rounding != 0 || qris.Total != 25410 {
		t.Fatalf("unexpected qris result: %+v", qris)
	}
}

func TestCalculateOrder_TaxesDisabledAndExactMultiple(t *testing.T) {
	res := CalculateOrder(OrderInput{
		Items:           []ItemInput{{BasePrice: 25000, Qty: 2}},
		ServiceEnabled:  false,
		ServiceBp:       500,
		TaxEnabled:      false,
		PBJTBp:          1000,
		CashRounding:    100,
		PointsPerAmount: 10000,
		PaymentMethod:   "cash",
	})
	if res.Total != 50000 || res.Rounding != 0 || res.ServiceAmount != 0 || res.TaxAmount != 0 {
		t.Fatalf("unexpected result: %+v", res)
	}
}

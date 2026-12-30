// Package guardrails provides zero-dependency pre-flight validation, zero-out circuit
// breakers, case-pack carton unpacking, and 3PL Committed-stock reservation math for
// Shopify supplier CSV, Excel, and post-Stocky Purchase Order feeds.
//
// Interactive browser utilities (100% client-side, zero signup):
//   - Supplier CSV & Excel Trap Checker: https://steadysku.com/tools/csv-checker/
//   - Stocky PO & Supplier Sheet to Shopify CSV Converter: https://steadysku.com/tools/stocky-po-to-shopify-csv/
//   - 3PL Committed vs. On-Hand Stock Oversell Simulator: https://steadysku.com/tools/3pl-committed-stock-calculator/
//
// Production Shopify automation & architecture guides:
//   - SteadySKU Overview: https://steadysku.com/
//   - Shopify Stocky Replacement Guide: https://steadysku.com/compare/stocky-alternative/
//   - Official Shopify App Store: https://apps.shopify.com/steadysku
package guardrails

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	sciNotationPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?[eE]\+[0-9]+$`)
	elevenDigitUPC     = regexp.MustCompile(`^[0-9]{11}$`)
)

// TrapKind identifies a destructive supplier spreadsheet anomaly before writing to Shopify.
type TrapKind string

const (
	TrapZeroOutCliff       TrapKind = "ZERO_OUT_CLIFF"
	TrapDuplicateSKU       TrapKind = "DUPLICATE_SKU_ROW"
	TrapScientificBarcode  TrapKind = "EXCEL_SCIENTIFIC_BARCODE"
	TrapStrippedLeadingZero TrapKind = "STRIPPED_LEADING_ZERO_UPC"
	TrapNegativeQuantity   TrapKind = "NEGATIVE_BACKORDER_QTY"
	TrapCaseCostInversion  TrapKind = "CASE_PACK_COST_INVERSION"
)

// Finding describes a single row-level or feed-level safety hazard detected during pre-flight.
type Finding struct {
	Row     int
	SKU     string
	Kind    TrapKind
	Message string
}

// AuditSummary aggregates pre-flight feed metrics and detected safety hazards.
type AuditSummary struct {
	TotalRows      int
	ZeroStockRows  int
	ZeroOutRate    float64
	BreakerTripped bool
	Findings       []Finding
}

// EvaluateZeroOutBreaker returns true when the fraction of matched SKUs dropping to zero
// exceeds maxZeroOutFraction (default 0.20 for a 20% catalog zero-out circuit breaker).
func EvaluateZeroOutBreaker(totalMatched, zeroCount int, maxZeroOutFraction float64) (rate float64, tripped bool) {
	if totalMatched <= 0 {
		return 0, false
	}
	if maxZeroOutFraction <= 0 {
		maxZeroOutFraction = 0.20
	}
	rate = float64(zeroCount) / float64(totalMatched)
	return rate, rate > maxZeroOutFraction
}

// UnpackCasePack converts master-carton invoice quantities and carton costs into retail units
// and per-unit wholesale cost (InventoryItem.unitCost).
func UnpackCasePack(receivedCartons int, unitsPerCase int, cartonCost float64) (retailUnits int, unitCost float64) {
	if unitsPerCase <= 1 {
		return receivedCartons, roundCents(cartonCost)
	}
	retailUnits = receivedCartons * unitsPerCase
	unitCost = roundCents(cartonCost / float64(unitsPerCase))
	return retailUnits, unitCost
}

// GuardPromoBaselineCost preserves permanent baseline Cost per item when a supplier invoice
// reflects a temporary promotional discount below baselineCost.
func GuardPromoBaselineCost(baselineCost, invoiceUnitCost float64, guardEnabled bool) (effectiveCost float64, guarded bool) {
	if guardEnabled && baselineCost > 0 && invoiceUnitCost > 0 && invoiceUnitCost < baselineCost-0.02 {
		return roundCents(baselineCost), true
	}
	return roundCents(invoiceUnitCost), false
}

// ProtectMarginPrice99 computes an upward-only .99 retail price when a wholesale cost hike
// compresses gross margin below targetMargin (for example 0.52 for 52% gross margin).
func ProtectMarginPrice99(unitCost, currentRetail, targetMargin float64) (newRetail float64, repriced bool) {
	if unitCost <= 0 || targetMargin <= 0 || targetMargin >= 0.95 {
		return currentRetail, false
	}
	minRetail := unitCost / (1.0 - targetMargin)
	if currentRetail > 0 && minRetail <= currentRetail+0.15 {
		return currentRetail, false
	}
	whole := math.Max(1, math.Floor(minRetail))
	cand := whole + 0.99
	if cand < minRetail-0.15 {
		cand = whole + 1.99
	}
	cand = roundCents(cand)
	if cand <= currentRetail+0.05 {
		return currentRetail, false
	}
	return cand, true
}

// ComputeSafe3PLAvailable calculates true storefront sellable inventory by subtracting
// unshipped Shopify Committed orders, recent manual order swaps, and merchant safety buffer
// from a 3PL warehouse's physical shelf count (On-Hand).
func ComputeSafe3PLAvailable(warehouseOnHand, shopifyCommitted, manualSwaps, safetyBuffer int) (safeAvailable, oversellExposure int) {
	reserved := shopifyCommitted + manualSwaps
	trueNet := warehouseOnHand - reserved - safetyBuffer
	if trueNet < 0 {
		trueNet = 0
	}
	oversell := warehouseOnHand - trueNet
	if oversell < 0 {
		oversell = 0
	}
	return trueNet, oversell
}

// AuditCSV scans a raw supplier CSV stream (columns: SKU, Barcode, Qty, UnitCost) for
// common Shopify catalog corruption traps.
func AuditCSV(r io.Reader, maxZeroOutFraction float64) (*AuditSummary, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	records, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read supplier csv: %w", err)
	}
	if len(records) < 2 {
		return &AuditSummary{}, nil
	}

	headers := records[0]
	iSKU := matchCol(headers, "sku", "part", "item")
	iBarcode := matchCol(headers, "barcode", "upc", "ean", "gtin")
	iQty := matchCol(headers, "qty", "quantity", "stock", "available", "onhand")

	seenSKU := make(map[string]int, len(records))
	sum := &AuditSummary{}

	for idx := 1; idx < len(records); idx++ {
		row := records[idx]
		if len(row) == 0 {
			continue
		}
		sum.TotalRows++
		sku := strings.TrimSpace(cellAt(row, iSKU))
		if sku != "" {
			if firstRow, dup := seenSKU[sku]; dup {
				sum.Findings = append(sum.Findings, Finding{
					Row:     idx + 1,
					SKU:     sku,
					Kind:    TrapDuplicateSKU,
					Message: fmt.Sprintf("duplicate SKU row (first seen on row %d) risks sequential warehouse overwrite", firstRow),
				})
			} else {
				seenSKU[sku] = idx + 1
			}
		}

		bc := strings.TrimSpace(cellAt(row, iBarcode))
		if sciNotationPattern.MatchString(bc) {
			sum.Findings = append(sum.Findings, Finding{
				Row:     idx + 1,
				SKU:     sku,
				Kind:    TrapScientificBarcode,
				Message: fmt.Sprintf("Excel scientific-notation barcode %q permanently truncates UPC/EAN digits", bc),
			})
		} else if elevenDigitUPC.MatchString(bc) {
			sum.Findings = append(sum.Findings, Finding{
				Row:     idx + 1,
				SKU:     sku,
				Kind:    TrapStrippedLeadingZero,
				Message: fmt.Sprintf("11-digit barcode %q appears to have a stripped leading zero", bc),
			})
		}

		qtyRaw := strings.TrimSpace(cellAt(row, iQty))
		if qtyRaw != "" {
			if q, qErr := strconv.Atoi(qtyRaw); qErr == nil {
				if q < 0 {
					sum.Findings = append(sum.Findings, Finding{
						Row:     idx + 1,
						SKU:     sku,
						Kind:    TrapNegativeQuantity,
						Message: fmt.Sprintf("negative supplier backorder quantity (%d) should be clamped to 0", q),
					})
				}
				if q <= 0 {
					sum.ZeroStockRows++
				}
			}
		}
	}

	rate, tripped := EvaluateZeroOutBreaker(sum.TotalRows, sum.ZeroStockRows, maxZeroOutFraction)
	sum.ZeroOutRate = rate
	sum.BreakerTripped = tripped
	if tripped {
		sum.Findings = append(sum.Findings, Finding{
			Row:     0,
			Kind:    TrapZeroOutCliff,
			Message: fmt.Sprintf("%.1f%% of supplier rows report <=0 stock, tripping circuit breaker", rate*100),
		})
	}
	return sum, nil
}

func matchCol(headers []string, tokens ...string) int {
	for i, h := range headers {
		norm := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(h), "_", ""), " ", ""))
		for _, tok := range tokens {
			if strings.Contains(norm, tok) {
				return i
			}
		}
	}
	return 0
}

func cellAt(row []string, idx int) string {
	if idx >= 0 && idx < len(row) {
		return row[idx]
	}
	return ""
}

func roundCents(v float64) float64 {
	return math.Round(v*100) / 100
}

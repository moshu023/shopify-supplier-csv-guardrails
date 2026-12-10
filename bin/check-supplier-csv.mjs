#!/usr/bin/env node
/**
 * Zero-dependency Shopify Supplier CSV Pre-Flight Trap Scanner
 * Detects the 6 most destructive distributor spreadsheet anomalies before touching Shopify Admin:
 *  1. >20% Zero-Out Cliff (truncated SFTP exports or renamed stock headers)
 *  2. Multi-Warehouse Duplicate SKU Overwrites ("last-row-wins" clobbering)
 *  3. Excel Scientific-Notation Barcode Corruption (e.g. 8.90123E+11) & Stripped Leading Zeros
 *  4. Negative Backorders & Non-Numeric Stock Strings ("Backordered", "Call", "20+")
 *  5. Wholesale Cost >= Retail MAP Margin Inversions (Case-pack vs. Each UOM flips)
 *  6. Unquoted European Comma Decimals Shift
 *
 * Browser GUI version (supports .xlsx & 1-click sanitized CSV download):
 *   https://steadysku.com/tools/csv-checker
 */

import fs from "node:fs";
import path from "node:path";

const fileArg = process.argv[2];
if (!fileArg) {
  console.error("Usage: node bin/check-supplier-csv.mjs <path-to-supplier.csv>");
  process.exit(1);
}

const raw = fs.readFileSync(path.resolve(process.cwd(), fileArg), "utf8").trim();
const lines = raw.split(/\r?\n/).filter(Boolean);
if (lines.length < 2) {
  console.error("CSV must contain a header row and at least one data row.");
  process.exit(1);
}

const headers = lines[0].split(",").map((h) => h.trim());
const findCol = (re) => headers.findIndex((h) => re.test(h));

const skuIdx = findCol(/sku|part|item/i);
const qtyIdx = findCol(/qty|quant|avail|stock|on_hand/i);
const costIdx = findCol(/cost|wholesale/i);
const priceIdx = findCol(/retail|map|msrp|price/i);
const barcodeIdx = findCol(/upc|ean|gtin|barcode/i);

const findings = [];
const seenSkus = new Map();
const strippedZeroMap = new Map();
let zeroStockCount = 0;
let totalRows = 0;

for (let i = 1; i < lines.length; i++) {
  const cols = lines[i].split(",").map((c) => c.trim());
  const rowNum = i + 1;
  totalRows++;

  if (cols.length !== headers.length) {
    findings.push({
      row: rowNum,
      severity: "CRITICAL",
      trap: "Column Shift / Unquoted Comma Decimal",
      detail: `Expected ${headers.length} columns but found ${cols.length} (check for European comma decimals like 8,50).`,
    });
    continue;
  }

  const sku = skuIdx >= 0 ? cols[skuIdx] : "";
  const qtyRaw = qtyIdx >= 0 ? cols[qtyIdx] : "";
  const costRaw = costIdx >= 0 ? cols[costIdx] : "";
  const priceRaw = priceIdx >= 0 ? cols[priceIdx] : "";
  const barcode = barcodeIdx >= 0 ? cols[barcodeIdx] : "";

  if (/^0+\d+$/.test(sku)) {
    strippedZeroMap.set(sku.replace(/^0+/, ""), { row: rowNum, original: sku });
  } else if (strippedZeroMap.has(sku)) {
    const orig = strippedZeroMap.get(sku);
    findings.push({
      row: rowNum,
      severity: "CRITICAL",
      trap: "Stripped Leading Zero SKU Collision",
      detail: `SKU "${sku}" collides with leading-zero SKU "${orig.original}" from row ${orig.row}.`,
    });
  }

  if (seenSkus.has(sku)) {
    const prev = seenSkus.get(sku);
    findings.push({
      row: rowNum,
      severity: "HIGH",
      trap: "Multi-Warehouse Duplicate SKU",
      detail: `SKU "${sku}" appeared earlier on row ${prev.row} (Qty ${prev.qty}) and again with Qty ${qtyRaw}. Sequential imports overwrite instead of summing.`,
    });
  }
  seenSkus.set(sku, { row: rowNum, qty: qtyRaw });

  if (/^\d+(\.\d+)?e\+\d+$/i.test(barcode) || /^\d+(\.\d+)?e\+\d+$/i.test(sku)) {
    findings.push({
      row: rowNum,
      severity: "CRITICAL",
      trap: "Excel Scientific Notation Corruption",
      detail: `Barcode/ID "${barcode || sku}" was truncated by Excel floating-point casting.`,
    });
  }

  const qtyNum = Number(qtyRaw);
  if (qtyRaw === "" || Number.isNaN(qtyNum)) {
    findings.push({
      row: rowNum,
      severity: "HIGH",
      trap: "Non-Numeric Stock Value",
      detail: `SKU "${sku}" has non-numeric quantity "${qtyRaw}".`,
    });
  } else {
    if (qtyNum < 0) {
      findings.push({
        row: rowNum,
        severity: "HIGH",
        trap: "Negative Backorder Quantity",
        detail: `SKU "${sku}" reports negative stock (${qtyNum}). Clamp to 0 before syncing.`,
      });
    }
    if (qtyNum <= 0) zeroStockCount++;
  }

  const costNum = Number(costRaw);
  const priceNum = Number(priceRaw);
  if (!Number.isNaN(costNum) && !Number.isNaN(priceNum) && priceNum > 0 && costNum >= priceNum) {
    findings.push({
      row: rowNum,
      severity: "HIGH",
      trap: "Cost >= Retail Margin Inversion (Possible Case-Pack Flip)",
      detail: `SKU "${sku}" wholesale cost ($${costNum.toFixed(2)}) exceeds retail MAP ($${priceNum.toFixed(2)}).`,
    });
  }
}

const zeroRate = totalRows > 0 ? (zeroStockCount / totalRows) * 100 : 0;
if (zeroRate > 20) {
  findings.unshift({
    row: 0,
    severity: "BLOCKER",
    trap: "Catalog Zero-Out Circuit Breaker (>20% Threshold)",
    detail: `${zeroStockCount} of ${totalRows} rows (${zeroRate.toFixed(1)}%) evaluate to <= 0 stock. Halt write before delisting active Shopify variants.`,
  });
}

console.log(`Scanned ${totalRows} rows against 6 Shopify pre-flight guardrails.`);
console.log(`Zero-Out Rate: ${zeroRate.toFixed(1)}% | Findings: ${findings.length}\n`);
for (const f of findings) {
  const loc = f.row > 0 ? `Row ${String(f.row).padEnd(3)}` : "GLOBAL ";
  console.log(`[${f.severity}] ${loc} | ${f.trap}: ${f.detail}`);
}

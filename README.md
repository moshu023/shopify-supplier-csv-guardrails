# Shopify Supplier CSV Trap Benchmarks & 3PL GraphQL Guardrails

Open-source pre-flight test fixtures, zero-dependency Node.js validator CLI, and Shopify Admin GraphQL (`2025-10`) patterns for preventing broken distributor spreadsheets and hourly 3PL feeds from zeroing out or overselling a Shopify catalog.

Maintained by the engineering team behind **[SteadySKU: Supplier & 3PL Sync](https://steadysku.com/)** ([Official Shopify App Store Listing](https://apps.shopify.com/steadysku)).

---

## Interactive Browser Tools (Zero Upload, Free, No Signup)

If you want to test a real `.csv`, `.tsv`, or `.xlsx` vendor sheet right now in your browser (100% client-side execution):

1. **[Shopify Supplier CSV & Excel Trap Checker](https://steadysku.com/tools/csv-checker/)**: Scans up to 50,000 rows locally for `>20%` zero-out cliffs, multi-warehouse duplicate SKUs, Excel `1.23E+11` barcode corruption, stripped leading zeros, negative backorders, and wholesale cost inversions, with 1-click sanitized UTF-8 CSV download.
2. **[Shopify Stocky PO & Supplier Sheet to Inventory CSV Converter](https://steadysku.com/tools/stocky-po-to-shopify-csv/)**: Unpacks distributor case-pack cartons, guards baseline `Cost per item` against temporary vendor promos, reprices compressed margins to `.99` with `retag-YYYY-MM-DD` POS shelf-label flags, and downloads ready-to-import Shopify Inventory CSVs.
3. **[Shopify 3PL Committed vs. On-Hand Oversell Simulator](https://steadysku.com/tools/3pl-committed-stock-calculator/)**: Models exact oversell exposure when 3PL shelf counts clobber unfulfilled Shopify `Committed` orders and generates copy-ready `inventorySetQuantities` GraphQL mutations.

---

## Quick Start (CLI Pre-Flight Scanner)

Requires Node.js 18+ (zero external npm dependencies):

```bash
git clone https://github.com/moshu023/shopify-supplier-csv-guardrails.git
cd shopify-supplier-csv-guardrails
npm test
```

Scan any distributor CSV file before importing into Shopify Admin:

```bash
node ./bin/check-supplier-csv.mjs ./path/to/vendor-feed.csv
```

Or import the zero-dependency Go guardrail package ([pkg.go.dev reference](https://pkg.go.dev/github.com/moshu023/shopify-supplier-csv-guardrails)):

```bash
go get github.com/moshu023/shopify-supplier-csv-guardrails@v1.0.0
```

---

## The 6 Destructive Supplier Spreadsheet Traps

| # | Failure Mode | Root Cause | Deep-Dive Engineering Guide |
| --- | --- | --- | --- |
| 1 | **The >20% Zero-Out Cliff** | Truncated midnight SFTP export or renamed quantity column causes naive sync apps to write `0` across active Shopify variants. | [Prevent Broken Supplier CSVs From Zeroing Out Shopify](https://steadysku.com/guides/prevent-shopify-inventory-zero-out-supplier-csv/) |
| 2 | **Excel `E+11` Barcode Truncation & Stripped Leading Zeros** | Double-clicking a CSV in Excel turns `004821` into `4821` and rounds 12-digit UPC / 13-digit EAN codes into `8.90123E+11`. | [Fix Shopify CSV Leading Zeros & Excel Scientific Notation](https://steadysku.com/guides/fix-shopify-csv-leading-zeros-scientific-notation/) |
| 3 | **3PL `On-Hand` Clobbering `Committed` Stock** | Hourly 3PL warehouse CSVs report physical shelf boxes (`On-Hand`), overwriting unfulfilled Shopify `Committed` orders and size swaps when pushed into `Available`. | [Shopify Committed vs. Available 3PL Overselling Fix](https://steadysku.com/guides/shopify-committed-vs-available-3pl-overselling-fix/) |
| 4 | **Unstructured Vendor PDF Price Lists** | Post-Stocky sunset, distributors emailing multi-page PDF quotes or carton multipliers break rigid CSV-only importers. | [Sync Supplier PDF Price Lists & Email Stock to Shopify](https://steadysku.com/guides/sync-supplier-pdf-price-lists-email-inventory-shopify/) |
| 5 | **Multi-Warehouse Duplicate SKU Rows** | East Coast (`Qty: 24`) listed above West Coast (`Qty: 0`) under the same SKU; sequential imports let the last row overwrite total stock with `0`. | [3PL Multi-Location & Split-Box Architecture](https://steadysku.com/solutions/3pl-committed-stock-sync/) |
| 6 | **Case-Pack vs. Each Cost Inversions** | Vendor flips unit of measure from single unit (`$16.00`) to Case of 12 (`$192.00`), corrupting `InventoryItem.unitCost` and COGS margin reports. | [Shopify Stocky Replacement & Unit Cost Guardrails](https://steadysku.com/compare/stocky-alternative/) |

---

## Production Shopify Automation

For hands-free daily sync from supplier **CSVs, multi-tab Excel workbooks, PDF price lists, plain-text warehouse emails, HTTPS URLs, and SFTP** (with configurable 20% zero-out circuit breakers, AI schema drift self-healing, 3PL split-box partial fulfillment tracking, and 1-click live snapshot rollback):

- **Shopify App Store**: [SteadySKU: Supplier & 3PL Sync](https://apps.shopify.com/steadysku) (Always-free Dry-Run tier available)
- **Engineering Guides & Comparisons**:
  - [All Shopify Inventory & 3PL Guides](https://steadysku.com/guides/)
  - [Stock Sync Alternative & Pricing Breakdown](https://steadysku.com/compare/stock-sync-alternative/)
  - [Stock Sync Modular Pricing Calculator (2026)](https://steadysku.com/compare/stock-sync-pricing/)
  - [EZ Inventory + EZ Fulfill All-in-One Alternative](https://steadysku.com/compare/ez-inventory-alternative/)
  - [Matrixify vs. Guarded Daily Supplier Sync](https://steadysku.com/compare/matrixify-vs-steadysku/)

## License

MIT

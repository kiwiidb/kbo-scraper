# KBO Sole Proprietorship Scraper Guide

## Overview

This guide explains how to scrape KBO (Kruispuntbank van Ondernemingen) update files to extract newly registered sole proprietorships.

## Understanding KBO Update Files

### File Structure

The KBO provides **daily update files** containing changes to the register. These are **delta/incremental updates**, not full snapshots.

#### Key Files:

| File | Description |
|------|-------------|
| `meta.csv` | Metadata about the update (date, version, extract number) |
| `enterprise_insert.csv` | Enterprises being added/updated in the register |
| `establishment_insert.csv` | Establishments (physical locations) being added/updated |
| `denomination_insert.csv` | Business names |
| `address_insert.csv` | Addresses (linked to establishments OR enterprises) |
| `activity_insert.csv` | NACE activity codes |
| `contact_insert.csv` | Contact information (email, phone, website) |
| `code.csv` | Lookup tables for all codes used in other files |
| `*_delete.csv` | Records being deleted from the register |

### Important Concept: INSERT vs NEW REGISTRATION

**⚠️ CRITICAL**: Records in `enterprise_insert.csv` are **database inserts**, NOT necessarily new registrations!

The `StartDate` field shows the **original registration date** of the business, which could be years ago.

**Example:**
```csv
"0515.930.924","AC","050","1",,,01-10-2017
```
- This enterprise appears in the INSERT file
- But it was originally registered on 01-10-2017 (not today!)
- It's appearing because of a status change, address update, or system migration

**To find TRULY NEW sole proprietorships:**
```python
# Filter by RECENT StartDate (e.g., last 7-30 days)
if start_date >= (datetime.now() - timedelta(days=30)):
    # This is a newly registered business
```

## Identifying Sole Proprietorships

### Key Field: `TypeOfEnterprise`

In `enterprise_insert.csv`, the `TypeOfEnterprise` column identifies the business type:

| Code | Dutch | French | English | Description |
|------|-------|--------|---------|-------------|
| `0` | Onbekend | Inconnu | Unknown | Unknown type |
| `1` | **Natuurlijk Persoon** | **Personne physique** | **Natural Person** | **Sole proprietorships** |
| `2` | Rechtspersoon | Personne morale | Legal Entity | Corporations, nonprofits, etc. |

**Filter for sole proprietorships:**
```python
if row['TypeOfEnterprise'] == '1':
    # This is a sole proprietorship
```

## Data Relationships

### Enterprise → Establishment → Address

KBO uses a hierarchical structure:

```
Enterprise (0700.478.966)
  └─ Establishment (2.384.802.309)
      └─ Address (Kerkstraat 75, 2060 Antwerpen)
```

**Why this matters:**
- Addresses are usually linked to **establishments**, not enterprises
- You must:
  1. Find sole proprietorships in `enterprise_insert.csv`
  2. Look up their establishments in `establishment_insert.csv`
  3. Find addresses in `address_insert.csv` using the establishment number

## Address Types

In `address_insert.csv`, the `TypeOfAddress` field indicates the address type:

| Code | Description |
|------|-------------|
| `REGO` | Registered Office (Zetel / Siège) - official legal address |
| `BAET` | Business Address Establishment (Vestigingsadres) |

**Best practice:** Prioritize `REGO` addresses when available, fall back to `BAET`.

## NACE Codes

Business activities are classified using NACE codes (Nomenclature statistique des Activités économiques dans la Communauté Européenne).

### Activity Classification

In `activity_insert.csv`:

| Classification | Description |
|----------------|-------------|
| `MAIN` | Main/Primary activity |
| `SECO` | Secondary activity |
| `ANCI` | Ancillary activity |

### NACE Versions

Multiple NACE versions exist:
- `2003` - Old classification
- `2008` - Previous classification
- `2025` - **Current/latest classification** ← Use this one!

**Example NACE codes:**
- `47910` - Retail sale via mail order houses or via Internet
- `62100` - Computer programming activities
- `96210` - Hairdressing and other beauty treatment

Look up descriptions in `code.csv`:
```python
WHERE Category = 'Nace2025' AND Language = 'NL' AND Code = '47910'
```

## Status Codes

In `enterprise_insert.csv`, the `Status` field shows the enterprise status:

| Code | Description |
|------|-------------|
| `AC` | Active |
| `ST` | Stopped |

Filter for active businesses: `Status == 'AC'`

## Usage Examples

### Basic Filter (Command Line)

```bash
# Extract sole proprietorships from last 7 days
awk -F',' 'NR==1 || ($4 == "\"1\"" && $7 >= "01-02-2026")' enterprise_insert.csv

# Count sole proprietorships by status
awk -F',' '$4 == "\"1\"" {print $2}' enterprise_insert.csv | sort | uniq -c
```

### Python Script (Provided)

Three scripts are included:

1. **`scrape_sole_proprietorships.py`** - Full-featured version (requires pandas)
2. **`scrape_sole_props_simple.py`** - Simplified version (no dependencies)
3. **`scrape_sole_props_complete.py`** - Complete version with establishment handling ✅ **RECOMMENDED**

#### Configuration

Edit these variables at the top of the script:

```python
DAYS_BACK = 30  # Get registrations from last 30 days
OUTPUT_FILE = "new_sole_proprietorships_complete.csv"
```

#### Running the Script

```bash
cd /path/to/KboOpenData_folder
python3 scrape_sole_props_complete.py
```

#### Output

The script creates a CSV file with:
- Enterprise number
- Business name
- Status
- Registration date
- Full address
- Municipality
- NACE code + description
- Email, phone, website (if available)

**Current Results (2026-02-11 update):**
- 600 sole proprietorships registered in last 30 days
- 95.3% have complete address and activity data
- 20.2% have contact information

## Data Completeness

### Why Some Data is Missing

Update files only contain **changes** since the last snapshot. For newly registered businesses:

1. **Day 0** - Enterprise registered (appears in `enterprise_insert.csv`)
2. **Day 0 or Day 1** - Establishment and address added (appears in `establishment_insert.csv` and `address_insert.csv`)
3. **Later** - Contact information may be added (appears in `contact_insert.csv`)

**Solution:**
- Process multiple daily updates and merge data
- Or access the full KBO database (not just updates)
- Or accept that some records will be incomplete

## Automation Strategy

### Daily Processing

To build a complete database of new sole proprietorships:

```bash
#!/bin/bash
# Daily KBO update processor

# 1. Download today's update
wget https://kbopub.economie.fgov.be/kbo-open-data/...

# 2. Extract and process
unzip KboOpenData_*.zip
python3 scrape_sole_props_complete.py

# 3. Append to master database
cat new_sole_proprietorships_complete.csv >> master_database.csv

# 4. Deduplicate by EnterpriseNumber
sort -t',' -k1,1 -u master_database.csv > master_database_unique.csv
```

### Data Enrichment

After extracting sole proprietorships, you can enrich with:

- **Company websites** - Google/Bing search for enterprise number + name
- **Social media** - LinkedIn, Facebook business pages
- **Reviews** - Google Reviews, Trustpilot
- **Financial data** - From other business databases
- **Phone validation** - Verify phone numbers are active
- **Email validation** - Verify email addresses exist

## Common Use Cases

### 1. Sales Leads Generation

Target newly registered businesses in specific sectors:

```python
# Filter by NACE code for specific industries
if nace_code.startswith('47'):  # Retail trade
    # Target with retail POS systems
```

### 2. Market Research

Analyze entrepreneurship trends:

```python
# Count new registrations by municipality
# Identify growing sectors by NACE code
# Track seasonal patterns
```

### 3. Compliance & Outreach

Government or industry organizations reaching new businesses:

```python
# Send welcome packages
# Offer regulatory guidance
# Connect to chambers of commerce
```

## Important Notes

1. **Personal Data (GDPR)**: Sole proprietorships are natural persons - be mindful of GDPR when processing/storing their data

2. **Data Quality**: Not all records have complete information - handle missing data gracefully

3. **Update Frequency**: KBO publishes updates daily - download regularly for complete coverage

4. **Enterprise Numbers**: Always use enterprise numbers as the primary key - they never change

5. **Duplicates**: Same enterprise can appear in multiple updates - deduplicate by enterprise number

## Resources

- **KBO Open Data Portal**: https://kbopub.economie.fgov.be/kbo-open-data/
- **KBO Official Search**: https://kbopub.economie.fgov.be/kbopub/
- **NACE Code Lookup**: https://nacev2.com/en
- **KBO Documentation**: https://economie.fgov.be/nl/themas/ondernemingen/kruispuntbank-van

## Script Output Example

```
================================================================================
KBO Sole Proprietorship Scraper - Complete Version
================================================================================
Loading enterprises...
  → Found 600 sole proprietorships registered in last 30 days
Loading establishments...
  → Mapped 572 establishments
Adding business names...
Adding addresses...
  → Found addresses for 572 enterprises
Adding business activities...
  → Found activities for 572 enterprises
Adding contact information...
  → Found 276 contact records
Loading NACE descriptions...
  → Loaded 3276 NACE descriptions

Saving results to new_sole_proprietorships_complete.csv...
✓ Saved 600 sole proprietorships

Top 10 municipalities:
  Antwerpen: 25
  Brussel: 15
  Gent: 12
  Liège: 12
  ...
```

## Troubleshooting

### Issue: "No sole proprietorships found"

- Check `DAYS_BACK` value - try increasing it
- Verify `TypeOfEnterprise` column in `enterprise_insert.csv`
- Check if update file is corrupted

### Issue: "Missing addresses/activities"

- This is normal - not all new registrations have complete data yet
- Process multiple days of updates to fill in gaps
- Check if establishment data exists in `establishment_insert.csv`

### Issue: "Encoding errors"

- KBO files use UTF-8 encoding
- Ensure your script opens files with `encoding='utf-8'`

---

**Questions?** Check the KBO Open Data documentation or examine the `code.csv` file for all lookup values.

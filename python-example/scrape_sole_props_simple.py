#!/usr/bin/env python3
"""
Simple KBO Sole Proprietorship Scraper (no dependencies)
Extracts newly registered sole proprietorships from KBO update files
"""

import csv
from datetime import datetime, timedelta
from collections import defaultdict

# Configuration
DAYS_BACK = 30  # Get registrations from last 30 days
OUTPUT_FILE = "new_sole_proprietorships.csv"


def parse_date(date_str):
    """Parse date in DD-MM-YYYY format"""
    try:
        return datetime.strptime(date_str, "%d-%m-%Y")
    except:
        return None


def load_enterprises():
    """Load and filter sole proprietorships from enterprise_insert.csv"""
    print("Loading enterprises...")
    sole_props = {}
    cutoff_date = datetime.now() - timedelta(days=DAYS_BACK)

    with open('enterprise_insert.csv', 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            # Filter for sole proprietorships (TypeOfEnterprise = '1')
            if row['TypeOfEnterprise'] == '1':
                start_date = parse_date(row['StartDate'])

                # Filter by date
                if start_date and start_date >= cutoff_date:
                    sole_props[row['EnterpriseNumber']] = {
                        'EnterpriseNumber': row['EnterpriseNumber'],
                        'Status': row['Status'],
                        'StartDate': row['StartDate'],
                        'StartDateObj': start_date
                    }

    print(f"  → Found {len(sole_props)} sole proprietorships registered in last {DAYS_BACK} days")
    return sole_props


def add_denominations(sole_props):
    """Add business names to sole proprietorships"""
    print("Adding business names...")

    with open('denomination_insert.csv', 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            ent_num = row['EntityNumber']
            # Get primary denomination (TypeOfDenomination = '001')
            if ent_num in sole_props and row['TypeOfDenomination'] == '001':
                sole_props[ent_num]['Denomination'] = row['Denomination']


def add_addresses(sole_props):
    """Add addresses to sole proprietorships"""
    print("Adding addresses...")

    with open('address_insert.csv', 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            ent_num = row['EntityNumber']
            # Get registered office address (TypeOfAddress = 'REGO')
            if ent_num in sole_props and row['TypeOfAddress'] == 'REGO':
                # Build full address
                address_parts = [
                    row.get('StreetNL', ''),
                    row.get('HouseNumber', ''),
                    row.get('Box', '')
                ]
                street = ' '.join([p for p in address_parts if p]).strip()

                sole_props[ent_num].update({
                    'Street': street,
                    'Zipcode': row.get('Zipcode', ''),
                    'Municipality': row.get('MunicipalityNL', ''),
                    'FullAddress': f"{street}, {row.get('Zipcode', '')} {row.get('MunicipalityNL', '')}".strip()
                })


def add_activities(sole_props):
    """Add main business activity (NACE code) to sole proprietorships"""
    print("Adding business activities...")

    with open('activity_insert.csv', 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            ent_num = row['EntityNumber']
            # Get main activity with latest NACE version
            if (ent_num in sole_props and
                row['Classification'] == 'MAIN' and
                row['NaceVersion'] == '2025' and
                'NaceCode' not in sole_props[ent_num]):
                sole_props[ent_num]['NaceCode'] = row['NaceCode']


def add_contacts(sole_props):
    """Add contact information to sole proprietorships"""
    print("Adding contact information...")

    try:
        with open('contact_insert.csv', 'r', encoding='utf-8') as f:
            reader = csv.DictReader(f)
            for row in reader:
                ent_num = row['EntityNumber']
                if ent_num in sole_props:
                    contact_type = row['ContactType']
                    value = row.get('Value', '')
                    sole_props[ent_num][contact_type] = value
    except FileNotFoundError:
        print("  → contact_insert.csv not found, skipping contacts")


def save_results(sole_props):
    """Save results to CSV file"""
    print(f"\nSaving results to {OUTPUT_FILE}...")

    # Define output columns
    columns = [
        'EnterpriseNumber',
        'Denomination',
        'Status',
        'StartDate',
        'FullAddress',
        'Street',
        'Zipcode',
        'Municipality',
        'NaceCode',
        'EMAIL',
        'TEL',
        'WEB'
    ]

    # Sort by date (newest first)
    sorted_props = sorted(
        sole_props.values(),
        key=lambda x: x.get('StartDateObj', datetime.min),
        reverse=True
    )

    with open(OUTPUT_FILE, 'w', encoding='utf-8', newline='') as f:
        writer = csv.DictWriter(f, fieldnames=columns, extrasaction='ignore')
        writer.writeheader()
        writer.writerows(sorted_props)

    print(f"✓ Saved {len(sorted_props)} sole proprietorships")


def print_summary(sole_props):
    """Print summary statistics"""
    print("\n" + "=" * 60)
    print("SUMMARY")
    print("=" * 60)
    print(f"Total sole proprietorships found: {len(sole_props)}")

    if sole_props:
        # Count by municipality
        municipalities = defaultdict(int)
        for prop in sole_props.values():
            muni = prop.get('Municipality', 'Unknown')
            municipalities[muni] += 1

        print(f"\nTop 5 municipalities:")
        for muni, count in sorted(municipalities.items(), key=lambda x: x[1], reverse=True)[:5]:
            print(f"  {muni}: {count}")

        print(f"\nSample records (first 5):")
        print("-" * 60)
        sorted_props = sorted(
            sole_props.values(),
            key=lambda x: x.get('StartDateObj', datetime.min),
            reverse=True
        )
        for prop in sorted_props[:5]:
            print(f"{prop['EnterpriseNumber']}: {prop.get('Denomination', 'N/A')}")
            print(f"  Started: {prop['StartDate']}")
            print(f"  Location: {prop.get('Municipality', 'N/A')}")
            print(f"  NACE: {prop.get('NaceCode', 'N/A')}")
            print()


def main():
    """Main execution function"""
    print("=" * 60)
    print("KBO Sole Proprietorship Scraper")
    print("=" * 60)

    # Load and filter enterprises
    sole_props = load_enterprises()

    if not sole_props:
        print("\nNo sole proprietorships found matching criteria.")
        return

    # Enrich with additional data
    add_denominations(sole_props)
    add_addresses(sole_props)
    add_activities(sole_props)
    add_contacts(sole_props)

    # Save results
    save_results(sole_props)

    # Print summary
    print_summary(sole_props)


if __name__ == "__main__":
    main()

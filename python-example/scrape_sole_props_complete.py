#!/usr/bin/env python3
"""
Complete KBO Sole Proprietorship Scraper
Handles enterprise -> establishment -> address relationships correctly
"""

import csv
from datetime import datetime, timedelta
from collections import defaultdict

# Configuration
DAYS_BACK = 30  # Get registrations from last 30 days
OUTPUT_FILE = "new_sole_proprietorships_complete.csv"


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
                        'JuridicalSituation': row['JuridicalSituation'],
                        'StartDate': row['StartDate'],
                        'StartDateObj': start_date
                    }

    print(f"  → Found {len(sole_props)} sole proprietorships registered in last {DAYS_BACK} days")
    return sole_props


def load_establishments(sole_props):
    """Map enterprises to their establishments"""
    print("Loading establishments...")
    enterprise_to_establishment = {}

    with open('establishment_insert.csv', 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            ent_num = row['EnterpriseNumber']
            if ent_num in sole_props:
                est_num = row['EstablishmentNumber']
                # Store first establishment (main one)
                if ent_num not in enterprise_to_establishment:
                    enterprise_to_establishment[ent_num] = est_num

    print(f"  → Mapped {len(enterprise_to_establishment)} establishments")
    return enterprise_to_establishment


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


def add_addresses(sole_props, enterprise_to_establishment):
    """Add addresses to sole proprietorships (from establishments)"""
    print("Adding addresses...")
    found_count = 0

    with open('address_insert.csv', 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            entity_num = row['EntityNumber']

            # Check if this is an establishment we're tracking
            for ent_num, est_num in enterprise_to_establishment.items():
                if entity_num == est_num or entity_num == ent_num:
                    # Build full address
                    address_parts = [
                        row.get('StreetNL', ''),
                        row.get('HouseNumber', ''),
                        row.get('Box', '')
                    ]
                    street = ' '.join([p for p in address_parts if p]).strip()

                    zipcode = row.get('Zipcode', '')
                    municipality = row.get('MunicipalityNL', '')
                    full_address = f"{street}, {zipcode} {municipality}".strip().strip(',').strip()

                    # Update if we don't have address yet or if this is REGO (registered office)
                    if 'FullAddress' not in sole_props[ent_num] or row['TypeOfAddress'] == 'REGO':
                        sole_props[ent_num].update({
                            'Street': street,
                            'Zipcode': zipcode,
                            'Municipality': municipality,
                            'FullAddress': full_address,
                            'AddressType': row['TypeOfAddress']
                        })
                        found_count += 1
                        break

    print(f"  → Found addresses for {found_count} enterprises")


def add_activities(sole_props, enterprise_to_establishment):
    """Add main business activity (NACE code) to sole proprietorships"""
    print("Adding business activities...")
    found_count = 0

    with open('activity_insert.csv', 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            entity_num = row['EntityNumber']

            # Check both enterprise and establishment numbers
            for ent_num, est_num in enterprise_to_establishment.items():
                if entity_num == est_num or entity_num == ent_num:
                    # Get main activity with latest NACE version
                    if (row['Classification'] == 'MAIN' and
                        row['NaceVersion'] == '2025' and
                        'NaceCode' not in sole_props[ent_num]):
                        sole_props[ent_num]['NaceCode'] = row['NaceCode']
                        found_count += 1
                        break

    print(f"  → Found activities for {found_count} enterprises")


def add_contacts(sole_props, enterprise_to_establishment):
    """Add contact information to sole proprietorships"""
    print("Adding contact information...")
    found_count = 0

    try:
        with open('contact_insert.csv', 'r', encoding='utf-8') as f:
            reader = csv.DictReader(f)
            for row in reader:
                entity_num = row['EntityNumber']

                # Check both enterprise and establishment numbers
                for ent_num, est_num in enterprise_to_establishment.items():
                    if entity_num == est_num or entity_num == ent_num:
                        contact_type = row['ContactType']
                        value = row.get('Value', '')
                        sole_props[ent_num][contact_type] = value
                        found_count += 1
                        break
    except FileNotFoundError:
        print("  → contact_insert.csv not found, skipping contacts")

    if found_count > 0:
        print(f"  → Found {found_count} contact records")


def load_nace_descriptions():
    """Load NACE code descriptions from code.csv"""
    print("Loading NACE descriptions...")
    nace_desc = {}

    with open('code.csv', 'r', encoding='utf-8') as f:
        reader = csv.DictReader(f)
        for row in reader:
            if row['Category'] == 'Nace2025' and row['Language'] == 'NL':
                nace_desc[row['Code']] = row['Description']

    print(f"  → Loaded {len(nace_desc)} NACE descriptions")
    return nace_desc


def save_results(sole_props, nace_desc):
    """Save results to CSV file"""
    print(f"\nSaving results to {OUTPUT_FILE}...")

    # Define output columns
    columns = [
        'EnterpriseNumber',
        'Denomination',
        'Status',
        'JuridicalSituation',
        'StartDate',
        'FullAddress',
        'Street',
        'Zipcode',
        'Municipality',
        'NaceCode',
        'NaceDescription',
        'EMAIL',
        'TEL',
        'WEB',
        'AddressType'
    ]

    # Sort by date (newest first)
    sorted_props = sorted(
        sole_props.values(),
        key=lambda x: x.get('StartDateObj', datetime.min),
        reverse=True
    )

    # Add NACE descriptions
    for prop in sorted_props:
        nace_code = prop.get('NaceCode', '')
        if nace_code and nace_code in nace_desc:
            prop['NaceDescription'] = nace_desc[nace_code]

    with open(OUTPUT_FILE, 'w', encoding='utf-8', newline='') as f:
        writer = csv.DictWriter(f, fieldnames=columns, extrasaction='ignore')
        writer.writeheader()
        writer.writerows(sorted_props)

    print(f"✓ Saved {len(sorted_props)} sole proprietorships")


def print_summary(sole_props):
    """Print summary statistics"""
    print("\n" + "=" * 80)
    print("SUMMARY")
    print("=" * 80)
    print(f"Total sole proprietorships found: {len(sole_props)}")

    # Count records with complete data
    with_address = sum(1 for p in sole_props.values() if p.get('Municipality'))
    with_activity = sum(1 for p in sole_props.values() if p.get('NaceCode'))
    with_contact = sum(1 for p in sole_props.values() if p.get('EMAIL') or p.get('TEL'))

    print(f"  → With address: {with_address} ({with_address/len(sole_props)*100:.1f}%)")
    print(f"  → With activity: {with_activity} ({with_activity/len(sole_props)*100:.1f}%)")
    print(f"  → With contact: {with_contact} ({with_contact/len(sole_props)*100:.1f}%)")

    if sole_props:
        # Count by municipality
        municipalities = defaultdict(int)
        for prop in sole_props.values():
            muni = prop.get('Municipality', 'Unknown')
            if muni:
                municipalities[muni] += 1

        if municipalities:
            print(f"\nTop 10 municipalities:")
            for muni, count in sorted(municipalities.items(), key=lambda x: x[1], reverse=True)[:10]:
                print(f"  {muni}: {count}")

        print(f"\nSample records (first 10):")
        print("=" * 80)
        sorted_props = sorted(
            sole_props.values(),
            key=lambda x: x.get('StartDateObj', datetime.min),
            reverse=True
        )
        for i, prop in enumerate(sorted_props[:10], 1):
            print(f"{i}. {prop['EnterpriseNumber']}: {prop.get('Denomination', 'N/A')}")
            print(f"   Started: {prop['StartDate']}")
            print(f"   Location: {prop.get('FullAddress', 'N/A')}")
            print(f"   Activity: {prop.get('NaceCode', 'N/A')}")
            if prop.get('EMAIL'):
                print(f"   Email: {prop.get('EMAIL')}")
            print()


def main():
    """Main execution function"""
    print("=" * 80)
    print("KBO Sole Proprietorship Scraper - Complete Version")
    print("=" * 80)

    # Load and filter enterprises
    sole_props = load_enterprises()

    if not sole_props:
        print("\nNo sole proprietorships found matching criteria.")
        return

    # Load establishments (needed for address/activity mapping)
    enterprise_to_establishment = load_establishments(sole_props)

    # Enrich with additional data
    add_denominations(sole_props)
    add_addresses(sole_props, enterprise_to_establishment)
    add_activities(sole_props, enterprise_to_establishment)
    add_contacts(sole_props, enterprise_to_establishment)

    # Load NACE descriptions
    nace_desc = load_nace_descriptions()

    # Save results
    save_results(sole_props, nace_desc)

    # Print summary
    print_summary(sole_props)


if __name__ == "__main__":
    main()

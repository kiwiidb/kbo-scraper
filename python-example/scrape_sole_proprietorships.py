#!/usr/bin/env python3
"""
KBO Sole Proprietorship Scraper
Extracts newly registered sole proprietorships from KBO update files
"""

import pandas as pd
from pathlib import Path
from datetime import datetime, timedelta

# Configuration
DATA_DIR = Path(__file__).parent
OUTPUT_FILE = DATA_DIR / "new_sole_proprietorships.csv"

# Date filter - set to None to get all, or specify days back
DAYS_BACK = 7  # Get registrations from last 7 days


def load_data():
    """Load all relevant CSV files"""
    print("Loading data files...")

    # Load main enterprise data
    enterprises = pd.read_csv(
        DATA_DIR / "enterprise_insert.csv",
        dtype={
            'EnterpriseNumber': str,
            'Status': str,
            'JuridicalSituation': str,
            'TypeOfEnterprise': str,
            'JuridicalForm': str,
            'JuridicalFormCAC': str
        }
    )

    # Load denominations (business names)
    denominations = pd.read_csv(
        DATA_DIR / "denomination_insert.csv",
        dtype={'EntityNumber': str}
    )

    # Load addresses
    addresses = pd.read_csv(
        DATA_DIR / "address_insert.csv",
        dtype={'EntityNumber': str}
    )

    # Load activities (NACE codes)
    activities = pd.read_csv(
        DATA_DIR / "activity_insert.csv",
        dtype={'EntityNumber': str}
    )

    # Load contacts (optional - may be empty)
    try:
        contacts = pd.read_csv(
            DATA_DIR / "contact_insert.csv",
            dtype={'EntityNumber': str}
        )
    except FileNotFoundError:
        contacts = pd.DataFrame(columns=['EntityNumber', 'ContactType', 'Value'])

    return enterprises, denominations, addresses, activities, contacts


def filter_sole_proprietorships(enterprises, days_back=None):
    """
    Filter for sole proprietorships (TypeOfEnterprise = '1')

    Args:
        enterprises: DataFrame with enterprise data
        days_back: If specified, only return registrations within this many days
    """
    print(f"Filtering for sole proprietorships...")

    # Filter for TypeOfEnterprise = '1' (Natural Person/Sole Proprietorship)
    sole_props = enterprises[enterprises['TypeOfEnterprise'] == '1'].copy()

    print(f"Found {len(sole_props)} sole proprietorships in update")

    # Parse StartDate
    sole_props['StartDate'] = pd.to_datetime(sole_props['StartDate'], format='%d-%m-%Y', errors='coerce')

    # Filter by date if specified
    if days_back:
        cutoff_date = datetime.now() - timedelta(days=days_back)
        recent = sole_props[sole_props['StartDate'] >= cutoff_date]
        print(f"  → {len(recent)} registered in last {days_back} days")
        return recent

    return sole_props


def enrich_with_names(sole_props, denominations):
    """Add business names to the sole proprietorships"""
    print("Adding business names...")

    # Get primary denomination (TypeOfDenomination = '001')
    primary_names = denominations[
        denominations['TypeOfDenomination'] == '001'
    ][['EntityNumber', 'Denomination']].rename(
        columns={'EntityNumber': 'EnterpriseNumber'}
    )

    # Merge
    enriched = sole_props.merge(
        primary_names,
        on='EnterpriseNumber',
        how='left'
    )

    return enriched


def enrich_with_addresses(sole_props, addresses):
    """Add addresses to the sole proprietorships"""
    print("Adding addresses...")

    # Get registered office addresses (TypeOfAddress = 'REGO')
    rego_addresses = addresses[
        addresses['TypeOfAddress'] == 'REGO'
    ][['EntityNumber', 'Zipcode', 'MunicipalityNL', 'StreetNL', 'HouseNumber', 'Box']].rename(
        columns={'EntityNumber': 'EnterpriseNumber'}
    )

    # Create full address field
    rego_addresses['FullAddress'] = (
        rego_addresses['StreetNL'].fillna('') + ' ' +
        rego_addresses['HouseNumber'].fillna('') + ' ' +
        rego_addresses['Box'].fillna('') + ', ' +
        rego_addresses['Zipcode'].fillna('') + ' ' +
        rego_addresses['MunicipalityNL'].fillna('')
    ).str.strip().str.replace(r'\s+', ' ', regex=True)

    # Merge
    enriched = sole_props.merge(
        rego_addresses,
        on='EnterpriseNumber',
        how='left'
    )

    return enriched


def enrich_with_activities(sole_props, activities):
    """Add main business activity (NACE code) to sole proprietorships"""
    print("Adding business activities...")

    # Get main activities (Classification = 'MAIN') using most recent NACE version
    main_activities = activities[
        (activities['Classification'] == 'MAIN') &
        (activities['NaceVersion'] == '2025')  # Use latest NACE version
    ][['EntityNumber', 'NaceCode']].rename(
        columns={'EntityNumber': 'EnterpriseNumber'}
    )

    # Take first main activity if multiple exist
    main_activities = main_activities.groupby('EnterpriseNumber').first().reset_index()

    # Merge
    enriched = sole_props.merge(
        main_activities,
        on='EnterpriseNumber',
        how='left'
    )

    return enriched


def enrich_with_contacts(sole_props, contacts):
    """Add contact information to sole proprietorships"""
    print("Adding contact information...")

    # Pivot contacts to have separate columns for email, phone, web
    contact_pivot = contacts.pivot_table(
        index='EntityNumber',
        columns='ContactType',
        values='Value',
        aggfunc='first'
    ).reset_index().rename(columns={'EntityNumber': 'EnterpriseNumber'})

    # Merge
    enriched = sole_props.merge(
        contact_pivot,
        on='EnterpriseNumber',
        how='left'
    )

    return enriched


def main():
    """Main execution function"""
    print("=" * 60)
    print("KBO Sole Proprietorship Scraper")
    print("=" * 60)

    # Load data
    enterprises, denominations, addresses, activities, contacts = load_data()

    # Filter for sole proprietorships
    sole_props = filter_sole_proprietorships(enterprises, days_back=DAYS_BACK)

    if len(sole_props) == 0:
        print("\nNo sole proprietorships found matching criteria.")
        return

    # Enrich with additional data
    sole_props = enrich_with_names(sole_props, denominations)
    sole_props = enrich_with_addresses(sole_props, addresses)
    sole_props = enrich_with_activities(sole_props, activities)
    sole_props = enrich_with_contacts(sole_props, contacts)

    # Select and reorder columns for output
    output_columns = [
        'EnterpriseNumber',
        'Denomination',
        'Status',
        'StartDate',
        'FullAddress',
        'Zipcode',
        'MunicipalityNL',
        'NaceCode',
        'EMAIL',
        'TEL',
        'WEB'
    ]

    # Keep only columns that exist
    output_columns = [col for col in output_columns if col in sole_props.columns]
    result = sole_props[output_columns]

    # Sort by StartDate (newest first)
    result = result.sort_values('StartDate', ascending=False)

    # Save to CSV
    result.to_csv(OUTPUT_FILE, index=False)
    print(f"\n✓ Saved {len(result)} sole proprietorships to: {OUTPUT_FILE}")

    # Display summary
    print("\n" + "=" * 60)
    print("SUMMARY")
    print("=" * 60)
    print(f"Total sole proprietorships found: {len(result)}")
    if not result.empty:
        print(f"Date range: {result['StartDate'].min()} to {result['StartDate'].max()}")
        print(f"\nTop 5 municipalities:")
        print(result['MunicipalityNL'].value_counts().head())

        print(f"\nSample records:")
        print(result.head()[['EnterpriseNumber', 'Denomination', 'StartDate', 'MunicipalityNL']])


if __name__ == "__main__":
    main()

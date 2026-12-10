#!/usr/bin/env python3
"""
Selvedge Drive-to-R2 Media Ingestor (Google Colab or Local Execution)

Reads the organized product image folder tree directly from mounted Google Drive
(/content/drive/MyDrive/...) or a local download, deduplicates by SHA-256,
detects real image MIME via Pillow (handling extensionless Drive files),
encodes 240w (card/edge thumb) and 1200w (zoom) WebP variants, uploads directly
to Cloudflare R2 ($0 egress), and emits:
  1) 017_product_media_sync.sql  (for Turso / SQLite)
  2) unmatched_media_review.csv  (any unmatched Drive items for human review)

Usage in Google Colab:
  !pip install -q pillow boto3
  from google.colab import drive
  drive.mount('/content/drive')
  !python3 colab_drive_media_ingest.py \
      --source "/content/drive/MyDrive/Product Images" \
      --sqlite-db /content/selvedge.db \
      --r2-account-id "$R2_ACCOUNT_ID" \
      --r2-access-key "$R2_ACCESS_KEY_ID" \
      --r2-secret-key "$R2_SECRET_ACCESS_KEY" \
      --r2-bucket selvedge-media \
      --public-base-url https://pub-xxxx.r2.dev
"""

import argparse
import csv
import difflib
import hashlib
import io
import json
import os
import re
import sqlite3
import time
from pathlib import Path

from PIL import Image, ImageOps


TOP_CATEGORY_MAP = {
    'bags': ('Non Apparel', 'Bags', ''),
    'drinkware': ('Non Apparel', 'Drinkwear', ''),
    'drinkwear': ('Non Apparel', 'Drinkwear', ''),
    'caps': ('Apparel', 'Caps', ''),
    'bottom wear': ('Apparel', 'Bottoms', ''),
    'hoodies': ('Apparel', 'Hoodies and Pullovers', ''),
    'jackets': ('Apparel', 'Jackets', ''),
    'polos': ('Apparel', 'Polo', ''),
    'shirts': ('Apparel', 'Shirt', ''),
    'sweatshirt and pullover': ('Apparel', 'Sweatshirt', ''),
    'tees': ('Apparel', 'Tee', ''),
    'kids': ('Apparel', '', 'Kids'),
    'women dresses': ('Apparel', 'Dress', 'Women'),
}

ALIAS_FIXES = {
    'fortea joggers': 'foretea joggers',
    'athletic tracks': 'atheltic tracks',
    're fleece joggers': 're urban fleece jogger',
    '15 6 cypress ecosmart': '15 6 cypress ecosmart hero backpack',
    '15 6 safire backpack': '15 6 safire backpack',
    'daphanie skort': 'daphne skort',
}


def norm_text(s: str) -> str:
    s = (s or '').lower()
    s = re.sub(r"['’\"®™]", '', s)
    s = re.sub(r'[^a-z0-9]+', ' ', s).strip()
    return ALIAS_FIXES.get(s, s)


def parse_angle(filename: str) -> tuple[str, int]:
    low = filename.lower()
    if re.search(r'\bfront\b', low):
        return 'front', 1
    if re.search(r'\bback\b', low):
        return 'back', 2
    if re.search(r'\bside\s*1?\b', low):
        return 'side_1', 3
    if re.search(r'\bside\s*2\b', low):
        return 'side_2', 4
    if re.search(r'\bdetail\b', low):
        return 'detail', 5
    return 'hero', 0


def parse_gender_dir(seg: str) -> str:
    s = norm_text(seg)
    if s in ('men', 'mens'):
        return 'Men'
    if s in ('women', 'womens'):
        return 'Women'
    if s in ('kids', 'kid'):
        return 'Kids'
    if s in ('unisex',):
        return 'Unisex'
    return ''


def strip_known_suffixes(stem: str, product_hint: str = '') -> str:
    s = re.sub(r'\.[^.]+$', '', stem.strip())
    s = re.sub(r'\b(front|back|side\s*1|side\s*2|side|detail)\b', '', s, flags=re.I)
    if product_hint:
        p_esc = re.escape(product_hint.strip())
        s = re.sub(f'^{p_esc}\\s*[-_]?\\s*', '', s, flags=re.I)
    return re.sub(r'^[\s\-_]+|[\s\-_]+$', '', s)


def encode_webp_variants(raw_bytes: bytes) -> tuple[str, int, int, bytes, bytes]:
    sha = hashlib.sha256(raw_bytes).hexdigest()
    with Image.open(io.BytesIO(raw_bytes)) as img:
        img = ImageOps.exif_transpose(img)
        if img.mode not in ('RGB', 'RGBA'):
            img = img.convert('RGBA' if 'A' in img.getbands() else 'RGB')
        orig_w, orig_h = img.size

        def make_variant(max_dim: int, quality: int) -> bytes:
            im = img.copy()
            im.thumbnail((max_dim, max_dim), Image.Resampling.LANCZOS)
            buf = io.BytesIO()
            im.save(buf, format='WEBP', quality=quality, method=6)
            return buf.getvalue()

        return sha, orig_w, orig_h, make_variant(1200, 84), make_variant(240, 80)


def load_db_catalog(sqlite_db: str):
    conn = sqlite3.connect(sqlite_db)
    products = []
    for pid, name, genre in conn.execute('SELECT id, product_name, genre FROM master_products').fetchall():
        products.append({'id': pid, 'name': name, 'norm': norm_text(name), 'genre': genre, 'kind': 'product'})
    master_items = []
    for mid, name, meta_raw in conn.execute("SELECT id, display_name, coalesce(meta_json,'{}') FROM master_items WHERE category='product'").fetchall():
        meta = json.loads(meta_raw or '{}')
        master_items.append({
            'id': mid,
            'name': name,
            'norm': norm_text(name),
            'category': meta.get('category', ''),
            'subcategory': meta.get('subcategory', ''),
            'kind': 'master_item',
        })
    conn.close()
    return products, master_items


def match_catalog(prod_guess: str, cat_hint: str, products: list, master_items: list):
    n = norm_text(prod_guess)
    if not n:
        return None, 0.0

    pool = master_items if cat_hint == 'Non Apparel' else (products + master_items)
    for row in pool:
        if row['norm'] == n:
            return row, 1.0

    best = None
    best_score = 0.0
    for row in pool:
        score = difflib.SequenceMatcher(None, n, row['norm']).ratio()
        if n in row['norm'] or row['norm'] in n:
            score = max(score, 0.88)
        if score > best_score:
            best_score = score
            best = row
    if best_score >= 0.78:
        return best, round(best_score, 3)
    return None, round(best_score, 3)


def sql_str(v: str) -> str:
    return "'" + str(v).replace("'", "''") + "'"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--source', required=True, help='Mounted Drive root or local downloaded image folder')
    ap.add_argument('--sqlite-db', required=True, help='Path to selvedge.db')
    ap.add_argument('--out-sql', default='017_product_media_sync.sql')
    ap.add_argument('--out-review', default='unmatched_media_review.csv')
    ap.add_argument('--r2-account-id', default=os.getenv('R2_ACCOUNT_ID', ''))
    ap.add_argument('--r2-access-key', default=os.getenv('R2_ACCESS_KEY_ID', ''))
    ap.add_argument('--r2-secret-key', default=os.getenv('R2_SECRET_ACCESS_KEY', ''))
    ap.add_argument('--r2-bucket', default=os.getenv('R2_BUCKET_NAME', 'selvedge-media'))
    ap.add_argument('--public-base-url', default=os.getenv('R2_PUBLIC_BASE_URL', ''))
    ap.add_argument('--r2-max-bytes', type=int, default=int(os.getenv('R2_MAX_STORAGE_BYTES', str(9 * 1024 * 1024 * 1024))), help='Hard storage cap in bytes (default 9 GiB under 10 GB R2 free tier)')
    ap.add_argument('--r2-max-writes', type=int, default=int(os.getenv('R2_MAX_MONTHLY_WRITES', '850000')), help='Hard monthly Class A write cap (default 850k under 1M R2 free tier)')
    ap.add_argument('--dry-run', action='store_true', help='Skip R2 upload and emit placeholder URLs')
    args = ap.parse_args()

    s3 = None
    if not args.dry_run and args.r2_account_id and args.r2_access_key and args.r2_secret_key:
        import boto3
        s3 = boto3.client(
            's3',
            endpoint_url=f'https://{args.r2_account_id}.r2.cloudflarestorage.com',
            aws_access_key_id=args.r2_access_key,
            aws_secret_access_key=args.r2_secret_key,
            region_name='auto',
        )

    products, master_items = load_db_catalog(args.sqlite_db)
    root = Path(args.source)
    sql_lines = ['-- Auto-generated Drive -> R2 Product Media Sync']
    unmatched = []
    seen_sha = set()
    linked_count = 0
    uploaded_bytes = 0
    write_ops = 0
    ts = int(time.time() * 1000)

    for dirpath, _, filenames in os.walk(root):
        for fname in sorted(filenames):
            if fname.startswith('.'):
                continue
            full_path = Path(dirpath)
            rel_parts = full_path.relative_to(root).parts
            if not rel_parts:
                continue

            top_cat, _, top_gender = TOP_CATEGORY_MAP.get(rel_parts[0].lower().strip(), ('Apparel', '', ''))
            gender = top_gender
            rest = list(rel_parts[1:])
            if rest and parse_gender_dir(rest[0]):
                gender = parse_gender_dir(rest[0])
                rest = rest[1:]

            prod_guess = rest[0] if rest else Path(fname).stem
            color_name = ''
            if len(rest) >= 2:
                color_name = strip_known_suffixes(rest[1], prod_guess)
            elif ' - ' in fname:
                color_name = strip_known_suffixes(fname, prod_guess)

            angle, sort_order = parse_angle(fname)
            raw_bytes = full_path.read_bytes()
            try:
                sha, w, h, webp_1200, webp_240 = encode_webp_variants(raw_bytes)
            except Exception:
                continue

            key_1200 = f'catalog/1200/{sha}.webp'
            key_240 = f'catalog/240/{sha}.webp'
            base = args.public_base_url.rstrip('/') or f'https://{args.r2_account_id}.r2.cloudflarestorage.com/{args.r2_bucket}'
            url_1200 = f'{base}/{key_1200}'
            url_240 = f'{base}/{key_240}'

            if s3 and sha not in seen_sha:
                pair_bytes = len(webp_1200) + len(webp_240)
                if uploaded_bytes + pair_bytes > args.r2_max_bytes or write_ops + 2 > args.r2_max_writes:
                    raise SystemExit(f'ABORTED: R2 free-tier safety cap reached ({uploaded_bytes}B, {write_ops} writes).')
                cache_hdr = 'public, max-age=31536000, immutable'
                s3.put_object(Bucket=args.r2_bucket, Key=key_1200, Body=webp_1200, ContentType='image/webp', CacheControl=cache_hdr)
                s3.put_object(Bucket=args.r2_bucket, Key=key_240, Body=webp_240, ContentType='image/webp', CacheControl=cache_hdr)
                uploaded_bytes += pair_bytes
                write_ops += 2

            if sha not in seen_sha:
                seen_sha.add(sha)
                asset_id = f'med_{sha[:12]}'
                rel_file = '/'.join(rel_parts + (fname,))
                sql_lines.append(
                    f"INSERT INTO media_assets (id, sha256, drive_path, mime_type, width, height, size_bytes, url_orig, url_1200, url_240, storage_mode, created_at) "
                    f"VALUES ({sql_str(asset_id)}, {sql_str(sha)}, {sql_str(rel_file)}, 'image/webp', {w}, {h}, {len(webp_1200)}, {sql_str(url_1200)}, {sql_str(url_1200)}, {sql_str(url_240)}, 'cloudflare-r2', {ts}) "
                    f"ON CONFLICT(sha256) DO NOTHING;"
                )

            match, score = match_catalog(prod_guess, top_cat, products, master_items)
            if not match:
                unmatched.append({'drive_path': '/'.join(rel_parts + (fname,)), 'product_guess': prod_guess, 'gender': gender, 'color': color_name, 'best_score': score})
                continue

            link_id = f"pml_{hashlib.md5(f'{sha}:{match[\"id\"]}:{gender}:{color_name}:{angle}'.encode()).hexdigest()[:12]}"
            pid = match['id'] if match['kind'] == 'product' else ''
            mid = match['id'] if match['kind'] == 'master_item' else ''
            sql_lines.append(
                f"INSERT INTO product_media_links (id, media_asset_id, product_id, master_item_id, gender, color_name, angle, sort_order, created_at) "
                f"VALUES ({sql_str(link_id)}, {sql_str('med_' + sha[:12])}, {sql_str(pid)}, {sql_str(mid)}, {sql_str(gender)}, {sql_str(color_name)}, {sql_str(angle)}, {sort_order}, {ts}) "
                f"ON CONFLICT(id) DO NOTHING;"
            )
            linked_count += 1

    Path(args.out_sql).write_text('\n'.join(sql_lines) + '\n', encoding='utf-8')
    with open(args.out_review, 'w', newline='', encoding='utf-8') as rf:
        writer = csv.DictWriter(rf, fieldnames=['drive_path', 'product_guess', 'gender', 'color', 'best_score'])
        writer.writeheader()
        writer.writerows(unmatched)

    print(f'Processed {len(seen_sha)} unique images, linked {linked_count} product media rows, {len(unmatched)} unmatched written to {args.out_review}.')


if __name__ == '__main__':
    main()

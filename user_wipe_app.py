import os
import csv
import io
from flask import Flask, request, jsonify
import psycopg2
import logging
from functools import wraps
from werkzeug.utils import secure_filename

app = Flask(__name__)

# Configure logging
logging.basicConfig(level=logging.INFO,
                   format='%(asctime)s - %(name)s - %(levelname)s - %(message)s')
logger = logging.getLogger(__name__)

# Database configuration
DB_CONFIG = {
    'dbname': os.environ.get('DB_NAME', 'postgres'),
    'user': os.environ.get('DB_USER', 'postgres'),
    'password': os.environ.get('DB_PASSWORD', ''),
    'host': os.environ.get('DB_HOST', 'localhost'),
    'port': os.environ.get('DB_PORT', '5432')
}

# Simple API key auth
API_KEY = os.environ.get('API_KEY', 'dev_api_key')

def require_api_key(f):
    @wraps(f)
    def decorated_function(*args, **kwargs):
        provided_key = request.headers.get('X-API-Key')
        if provided_key != API_KEY:
            return jsonify({"error": "Unauthorized - Invalid API Key"}), 401
        return f(*args, **kwargs)
    return decorated_function

def get_db_connection():
    """Create and return a database connection"""
    try:
        conn = psycopg2.connect(**DB_CONFIG)
        return conn
    except Exception as e:
        logger.error(f"Database connection error: {e}")
        raise

def delete_user_from_all_tables(conn, discord_user_ids):
    """Delete users from all tables and handle referral tracking"""
    try:
        with conn.cursor() as cur:
            # Step 1: Get referral information before deletion
            query = """
            SELECT discord_user_id, referred_by_code
            FROM poker_party_v3.referral_tracker
            WHERE discord_user_id = ANY(%s)
            """
            cur.execute(query, (discord_user_ids,))
            referral_data = cur.fetchall()
            
            # Create a dict to count how many users each referrer code has
            referrer_counts = {}
            for user_id, referred_by_code in referral_data:
                if referred_by_code and referred_by_code.strip():
                    if referred_by_code in referrer_counts:
                        referrer_counts[referred_by_code] += 1
                    else:
                        referrer_counts[referred_by_code] = 1
            
            # Step 2: Delete from all tables in proper order
            tables = [
                "poker_party_v3.referral_tracker",
                "poker_party_v3.player_events",
                "poker_party_v3.wallet_transaction",
                "poker_party_v3.player_wallet",
                "poker_party_v3.user"
            ]
            
            deletion_counts = {}
            for table in tables:
                query = f"DELETE FROM {table} WHERE discord_user_id = ANY(%s) RETURNING discord_user_id"
                cur.execute(query, (discord_user_ids,))
                deleted = cur.fetchall()
                deletion_counts[table] = len(deleted)
            
            # Step 3: Update referrer counters
            for referrer_code, decrement_by in referrer_counts.items():
                query = """
                UPDATE poker_party_v3.referral_tracker
                SET 
                    redeemed_claims = GREATEST(0, redeemed_claims - %s),
                    redeemed_and_settled_claims = GREATEST(0, redeemed_and_settled_claims - %s),
                    redeemable_claims = redeemable_claims + %s
                WHERE referral_code = %s
                RETURNING referral_code
                """
                cur.execute(query, (decrement_by, decrement_by, decrement_by, referrer_code))
                updated = cur.fetchone()
                if updated:
                    logger.info(f"Updated referrer {referrer_code}: decremented by {decrement_by}")
                else:
                    logger.warning(f"Referrer code {referrer_code} not found")
            
            conn.commit()
            return {
                "deleted_records": deletion_counts,
                "updated_referrers": referrer_counts
            }
    except Exception as e:
        conn.rollback()
        logger.error(f"Error during deletion: {e}")
        raise

@app.route('/health', methods=['GET'])
def health_check():
    return jsonify({"status": "healthy"})

@app.route('/api/wipe-users', methods=['POST'])
@require_api_key
def wipe_users():
    if 'file' not in request.files:
        return jsonify({"error": "No file provided"}), 400
    
    file = request.files['file']
    if not file.filename:
        return jsonify({"error": "No file selected"}), 400
    
    if not file.filename.endswith('.csv'):
        return jsonify({"error": "File must be a CSV"}), 400
    
    try:
        # Read CSV content
        stream = io.StringIO(file.stream.read().decode("UTF8"), newline=None)
        discord_user_ids = []
        csv_reader = csv.reader(stream)
        
        for row in csv_reader:
            if row and row[0].strip():  # Skip empty rows
                discord_user_ids.append(row[0].strip())
        
        if not discord_user_ids:
            return jsonify({"error": "No valid Discord user IDs found in CSV"}), 400
            
        logger.info(f"Processing {len(discord_user_ids)} Discord user IDs")
        
        # Connect to DB and perform deletions
        conn = get_db_connection()
        result = delete_user_from_all_tables(conn, discord_user_ids)
        conn.close()
        
        return jsonify({
            "status": "success",
            "message": f"Successfully processed {len(discord_user_ids)} Discord user IDs",
            "details": result
        })
    
    except Exception as e:
        logger.error(f"Error processing request: {e}")
        return jsonify({"error": str(e)}), 500

# Alternative endpoint that accepts JSON payload with list of IDs
@app.route('/api/wipe-users-json', methods=['POST'])
@require_api_key
def wipe_users_json():
    data = request.get_json()
    
    if not data or 'discord_user_ids' not in data:
        return jsonify({"error": "Missing required field: discord_user_ids"}), 400
    
    discord_user_ids = data['discord_user_ids']
    
    if not isinstance(discord_user_ids, list) or not discord_user_ids:
        return jsonify({"error": "discord_user_ids must be a non-empty list"}), 400
    
    try:
        logger.info(f"Processing {len(discord_user_ids)} Discord user IDs")
        
        # Connect to DB and perform deletions
        conn = get_db_connection()
        result = delete_user_from_all_tables(conn, discord_user_ids)
        conn.close()
        
        return jsonify({
            "status": "success",
            "message": f"Successfully processed {len(discord_user_ids)} Discord user IDs",
            "details": result
        })
    
    except Exception as e:
        logger.error(f"Error processing request: {e}")
        return jsonify({"error": str(e)}), 500

if __name__ == '__main__':
    port = int(os.environ.get('PORT', 5000))
    app.run(host='0.0.0.0', port=port)

# Discord User Purger

A specialized service for safely removing Discord user data from the database while properly handling referral tracking.

## Overview

The Discord User Wiper provides a secure API for removing user data across multiple database tables. It:

1. Deletes user records from all related tables
2. Properly decrements referral tracking counters
3. Returns statistics about the performed operations

## API Endpoints

### `POST /api/wipe-users-json`
Delete users via JSON payload.

**Request:**
```bash
curl -X POST \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your_api_key" \
  -d '{"discord_user_ids": ["667747950553858069", "1344016573068742719"]}' \
  https://your-service-url/api/wipe-users-json
```
- dev: discord-user-purger-dev-4b0077.develop.erth.xyz
- staging: discord-user-purger-staging-4b0077.develop.erth.xyz
- prod: discord-user-purger-prod-4b0077.erth.xyz


### `POST /api/wipe-users`
Delete users via CSV file upload.

**Request:**
```bash
curl -X POST \
  -H "X-API-Key: your_api_key" \
  -F "file=@users_to_delete.csv" \
  https://your-service-url/api/wipe-users
```

- dev: discord-user-purger-dev-4b0077.develop.erth.xyz
- staging: discord-user-purger-staging-4b0077.develop.erth.xyz
- prod: discord-user-purger-prod-4b0077.erth.xyz
  
### `GET /health`
Health check endpoint.

## Development

### Local Setup

1. Install dependencies:
   ```bash
   pip install -r requirements.txt
   ```

2. Configure environment variables:
   ```bash
   export DB_NAME=postgres
   export DB_USER=postgres
   export DB_PASSWORD=your_password
   export DB_HOST=your_db_host
   export DB_PORT=5432
   export API_KEY=your_secure_api_key
   ```

3. Run the application:
   ```bash
   python user_wipe_app.py
   ```

### Docker

Build and run locally with Docker:

```bash
docker build -t discord-user-wiper .
docker run -p 5000:5000 \
  -e DB_NAME=postgres \
  -e DB_USER=postgres \
  -e DB_PASSWORD=your_password \
  -e DB_HOST=your_db_host \
  -e DB_PORT=5432 \
  -e API_KEY=your_secure_api_key \
  discord-user-wiper
```


### Deployment Process

Pushing to the following branches will trigger automatic deployment:
- `main` → Production
- `staging` → Staging
- `development` → Development

## Database Tables Affected

The service cleans data from the following tables:
- `poker_party_v3.referral_tracker`
- `poker_party_v3.player_events`
- `poker_party_v3.wallet_transaction`
- `poker_party_v3.player_wallet`
- `poker_party_v3.user`

## Example Response

A successful operation returns:

```json
{
  "status": "success",
  "message": "Successfully processed 3 Discord user IDs",
  "details": {
    "deleted_records": {
      "poker_party_v3.referral_tracker": 3,
      "poker_party_v3.player_events": 12,
      "poker_party_v3.wallet_transaction": 48,
      "poker_party_v3.player_wallet": 3,
      "poker_party_v3.user": 3
    },
    "updated_referrers": {
      "8ACE78": 1
    }
  }
}
```

## Security Considerations

- API is protected by an API key
- Runs with non-root user in container (UID 1001)
- Database credentials securely managed

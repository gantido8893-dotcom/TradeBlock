# TradeBlock

Demo trading simulator (virtual money only). See TradeBlock.md in project docs for full spec.

## Structure
- web/ Next.js app (Vercel project root: web)
- pi/ Go API (Vercel project root: pi)
- supabase/ migrations and seed

## Local env
Copy web/.env.example to web/.env.local and pi/.env.example to pi/.env.
Never commit real secrets.

# Event Management API

Basic Go + [Gin](https://gin-gonic.com/) API setup, connected to [Supabase](https://supabase.com) (Postgres).
## Local setup

1. Create a Supabase project at https://supabase.com/dashboard.
2. Copy the pooled connection string from **Project Settings > Database >
   Connection pooling** (port 6543).
3. `cp .env.example .env` and set `DATABASE_URL`.
4. Run it:

   ```bash
   go run .
   ```

5. Check it's alive:

   ```bash
   curl localhost:8080/health
   ```

## API documentation

Full API documentation (endpoints, request/response schemas, auth) is served as interactive Swagger UI at [`/docs`](http://localhost:8080/docs) once the server is running.

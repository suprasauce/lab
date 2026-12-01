"""Read existing backtest records from the shared PostgreSQL database."""
import os

import psycopg


def connect():
    dsn = os.environ.get("DATABASE_URL")
    if not dsn:
        raise RuntimeError("DATABASE_URL is required in the OS environment")
    return psycopg.connect(dsn, connect_timeout=10, autocommit=True)


def list_backtests(user_id):
    with connect() as connection:
        rows = connection.execute(
            "SELECT id, status, created_at FROM lab.backtests WHERE user_id = %s ORDER BY created_at DESC;",
            (user_id,),
        ).fetchall()
    return [{"id": str(id), "status": status, "created_at": created_at} for id, status, created_at in rows]


def get_backtest(id, user_id):
    with connect() as connection:
        row = connection.execute(
            "SELECT id, status, results, script FROM lab.backtests WHERE id = %s AND user_id = %s;",
            (id, user_id),
        ).fetchone()
    if row is None:
        return None
    id, status, results, script = row
    response = {"id": str(id), "status": status, "script": script}
    if status == "PENDING":
        return response
    if status == "COMPLETED":
        response.update({key: results[key] for key in ("summary", "positions", "trades") if key in results})
    elif status == "FAILED":
        if not results.get("error"):
            raise ValueError("Missing failure details")
        response["error"] = results["error"]
    else:
        raise ValueError("Unsupported backtest status")
    return response

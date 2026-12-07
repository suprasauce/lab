"""SQL against the existing lab schema; callers own write transactions."""

import os

import psycopg


def connect():
    dsn = os.environ.get("DATABASE_URL")
    if not dsn:
        raise RuntimeError("DATABASE_URL is required in the OS environment")
    # Metadata reads must not open a transaction while Breeze is being called.
    return psycopg.connect(dsn, connect_timeout=10, autocommit=True)


def get_underlying_id(connection, symbol):
    with connection.cursor() as cursor:
        cursor.execute("SELECT id FROM lab.underlyings WHERE symbol = %s", (symbol,))
        row = cursor.fetchone()
    if row is None:
        raise ValueError(f"Underlying {symbol!r} does not exist in lab.underlyings")
    return row[0]


def get_option_expiry_id(connection, underlying_id, expiry):
    with connection.cursor() as cursor:
        cursor.execute(
            "SELECT id FROM lab.option_expiry WHERE underlying_id = %s AND expiry_date = %s",
            (underlying_id, expiry),
        )
        row = cursor.fetchone()
    if row is None:
        raise ValueError(f"Expiry {expiry} must already exist for this underlying in lab.option_expiry")
    return row[0]


def get_option_contract_id(connection, underlying_id, expiry_id, strike, option_type):
    with connection.cursor() as cursor:
        cursor.execute(
            """SELECT id FROM lab.option_contracts
               WHERE underlying_id = %s AND expiry_id = %s AND strike_price = %s AND option_type = %s""",
            (underlying_id, expiry_id, strike, option_type),
        )
        row = cursor.fetchone()
    return row[0] if row else None


def has_option_trading_symbol(connection):
    with connection.cursor() as cursor:
        cursor.execute(
            """SELECT EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = 'lab' AND table_name = 'option_contracts'
                 AND column_name = 'tradingsymbol')"""
        )
        return cursor.fetchone()[0]


def insert_option_contract(connection, underlying_id, expiry_id, strike, option_type, trading_symbol=None):
    columns = "underlying_id, expiry_id, strike_price, option_type"
    placeholders = "%s, %s, %s, %s"
    values = (underlying_id, expiry_id, strike, option_type)
    if trading_symbol is not None:
        columns += ", tradingsymbol"
        placeholders += ", %s"
        values += (trading_symbol,)
    with connection.cursor() as cursor:
        # Only fixed column/placeholder fragments are interpolated; values are bound.
        cursor.execute(
            f"""INSERT INTO lab.option_contracts ({columns})
               VALUES ({placeholders})
               ON CONFLICT (expiry_id, strike_price, option_type) DO NOTHING
               RETURNING id""", values,
        )
        row = cursor.fetchone()
    return row[0] if row else None


def insert_option_candles(connection, rows):
    with connection.cursor() as cursor:
        cursor.executemany(
            """INSERT INTO lab.option_candles
                   (option_contract_id, start_time, timeframe, open, high, low, close, volume)
               VALUES (%s, %s, %s, %s, %s, %s, %s, %s)
               ON CONFLICT (option_contract_id, timeframe, start_time) DO NOTHING""", rows,
        )
        return cursor.rowcount


def insert_underlying_candles(connection, rows):
    with connection.cursor() as cursor:
        cursor.executemany(
            """INSERT INTO lab.underlying_candles
                   (underlying_id, start_time, timeframe, open, high, low, close, volume)
               VALUES (%s, %s, %s, %s, %s, %s, %s, %s)
               ON CONFLICT (underlying_id, timeframe, start_time) DO NOTHING""", rows,
        )
        return cursor.rowcount


def upsert_option_candles(connection, rows):
    """FYERS refresh: replace market values, including nullable IV."""
    with connection.cursor() as cursor:
        cursor.executemany(
            """INSERT INTO lab.option_candles
                   (option_contract_id, start_time, timeframe, open, high, low, close, volume, iv)
               VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)
               ON CONFLICT (option_contract_id, timeframe, start_time) DO UPDATE SET
                   open = EXCLUDED.open, high = EXCLUDED.high, low = EXCLUDED.low,
                   close = EXCLUDED.close, volume = EXCLUDED.volume, iv = EXCLUDED.iv,
                   updated_at = NOW()""", rows,
        )
        return cursor.rowcount


def upsert_underlying_candles(connection, rows):
    """FYERS refresh: retain identity/creation time and replace OHLCV."""
    with connection.cursor() as cursor:
        cursor.executemany(
            """INSERT INTO lab.underlying_candles
                   (underlying_id, start_time, timeframe, open, high, low, close, volume)
               VALUES (%s, %s, %s, %s, %s, %s, %s, %s)
               ON CONFLICT (underlying_id, timeframe, start_time) DO UPDATE SET
                   open = EXCLUDED.open, high = EXCLUDED.high, low = EXCLUDED.low,
                   close = EXCLUDED.close, volume = EXCLUDED.volume, updated_at = NOW()""", rows,
        )
        return cursor.rowcount


def is_option_chain_fetched(connection, expiry_id):
    """Whether the expiry's full 45-DTE, 1-minute chain was ingested."""
    with connection.cursor() as cursor:
        cursor.execute("SELECT option_chain_fetched FROM lab.option_expiry WHERE id = %s", (expiry_id,))
        row = cursor.fetchone()
    if row is None:
        raise ValueError("Option expiry no longer exists")
    return bool(row[0])


def mark_option_chain_fetched(connection, expiry_id):
    """Called within the transaction after all 1-minute chain inserts succeed."""
    with connection.cursor() as cursor:
        cursor.execute("UPDATE lab.option_expiry SET option_chain_fetched = TRUE WHERE id = %s", (expiry_id,))
        if cursor.rowcount != 1:
            raise RuntimeError("Option expiry could not be marked fetched")


def get_underlying_candles(connection, underlying_id, start, end):
    with connection.cursor() as cursor:
        cursor.execute(
            """SELECT start_time, timeframe, open, high, low, close, volume
               FROM lab.underlying_candles
               WHERE underlying_id = %s AND timeframe = '1m'
                 AND start_time >= %s AND start_time < %s
               ORDER BY start_time""", (underlying_id, start, end),
        )
        return cursor.fetchall()

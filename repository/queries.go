package repository

const QueryGetAvailableInstruments = `
 WITH candles AS (
   SELECT underlying_id,
          (MIN(start_time) AT TIME ZONE 'Asia/Kolkata')::date AS available_from,
          (MAX(start_time) AT TIME ZONE 'Asia/Kolkata')::date AS available_to
   FROM lab.underlying_candles WHERE timeframe = '1m' GROUP BY underlying_id
 ), options AS (
   SELECT underlying_id, expiry_type, MIN(expiry_date) AS available_from,
          MAX(expiry_date) AS available_to
   FROM lab.option_expiry WHERE option_chain_fetched = TRUE
   GROUP BY underlying_id, expiry_type
 )
 SELECT u.symbol, c.available_from, c.available_to, o.expiry_type,
        o.available_from, o.available_to
 FROM lab.underlyings u
 JOIN candles c ON c.underlying_id = u.id
 LEFT JOIN options o ON o.underlying_id = u.id
 ORDER BY u.symbol, o.expiry_type;
`

const queryGetExpiry = `
	WITH expiries AS (
		SELECT e.expiry_date, ROW_NUMBER() OVER (ORDER BY e.expiry_date) AS ordinal
		FROM lab.option_expiry AS e
		JOIN lab.underlyings AS u ON u.id = e.underlying_id
		WHERE u.symbol = $1
 AND (e.expiry_type = $2 OR ($2::text = 'WEEKLY' AND e.expiry_type = 'MONTHLY'))
	)
	SELECT expiry_date
	FROM expiries
	WHERE ordinal = (
		SELECT MIN(ordinal) FROM expiries WHERE expiry_date >= $3::date
	) + $4::bigint;
`

const queryGetIndicatorCandles = `
	SELECT c.start_time, c.timeframe, c.open, c.high, c.low, c.close, c.volume
	FROM lab.underlying_candles AS c
	JOIN lab.underlyings AS u ON u.id = c.underlying_id
	WHERE u.symbol = $1 AND c.timeframe = '1m'
	UNION ALL
	SELECT c.start_time, c.timeframe, c.open, c.high, c.low, c.close, c.volume
	FROM lab.option_candles AS c
	JOIN lab.option_contracts AS o ON o.id = c.option_contract_id
	WHERE o.tradingsymbol = $1 AND c.timeframe = '1m'
	ORDER BY start_time ASC;
`

// QueryCreateBacktest inserts a backtest using the database defaults for status and results.
const QueryCreateBacktest = `
	INSERT INTO lab.backtests (user_id, script)
	VALUES ($1, $2)
	RETURNING id;
`

const QueryGetBacktest = `
	SELECT id, script
	FROM lab.backtests
	WHERE id = $1;
`

const QueryGetBacktestResults = `
	SELECT id, status, results
	FROM lab.backtests
	WHERE id = $1 AND user_id = $2;
`

const QueryGetBacktestStatus = `
 SELECT id, status,
        CASE WHEN status = 'FAILED' THEN COALESCE(results->>'error', '') ELSE '' END AS error
 FROM lab.backtests
 WHERE id = $1 AND user_id = $2;
`

const QueryGetBacktestScript = `
	SELECT id, script
	FROM lab.backtests
	WHERE id = $1 AND user_id = $2;
`

const QueryUpdateBacktest = `
	UPDATE lab.backtests
	SET status = $2, results = $3::jsonb, updated_at = NOW()
	WHERE id = $1;
`

const queryGetUnderlying = `
	SELECT id, symbol
	FROM lab.underlyings
	WHERE symbol = $1;
`

const queryGetExpiries = `
	SELECT expiry_date
	FROM lab.option_expiry
	WHERE underlying_id = $1
	  AND expiry_date BETWEEN $2::date AND $3::date
	  AND ($4::text = '' OR expiry_type::text = $4::text
	       OR ($4::text = 'WEEKLY' AND expiry_type = 'MONTHLY'))
	ORDER BY expiry_date ASC;
`

const queryGetOptionChainStatus = `
 SELECT e.id, e.option_chain_fetched
 FROM lab.option_expiry AS e
 JOIN lab.underlyings AS u ON u.id = e.underlying_id
 WHERE u.symbol = $1 AND e.expiry_date = $2::date;
`

const queryGetOptionTradingSymbol = `
 SELECT c.tradingsymbol
 FROM lab.option_contracts AS c
 JOIN lab.option_expiry AS e ON e.id = c.expiry_id
 WHERE c.underlying_id = $1 AND e.underlying_id = $1
   AND e.expiry_date = $2::date
   AND c.strike_price = $3 AND c.option_type = $4;
`

const queryGetOptionContractByTradingSymbol = `
 SELECT c.id, c.underlying_id, c.expiry_id, e.expiry_date, c.strike_price, c.option_type, u.symbol, e.lot_size
 FROM lab.option_contracts AS c
 JOIN lab.option_expiry AS e ON e.id = c.expiry_id
 JOIN lab.underlyings AS u ON u.id = c.underlying_id
 WHERE c.tradingsymbol = $1;
`

const queryGetUnderlyingCandle = `
	SELECT start_time, timeframe, open, high, low, close, volume
	FROM lab.underlying_candles
	WHERE underlying_id = $1
	  AND timeframe = $2
	  AND start_time >= $3
	ORDER BY start_time ASC
	LIMIT 1;
`

const queryGetUnderlyingCandles = `
	SELECT start_time, timeframe, open, high, low, close, volume
	FROM lab.underlying_candles
	WHERE underlying_id = $1
	  AND timeframe = $2
	  AND start_time >= $3
	  AND start_time < $4
	ORDER BY start_time ASC;
`

const queryGetOptionCandles = `
	SELECT start_time, timeframe, open, high, low, close, volume
	FROM lab.option_candles
	WHERE option_contract_id = $1
	  AND timeframe = $2
	  AND start_time >= $3
	  AND start_time <= $4
	ORDER BY start_time ASC;
`

const queryGetOptionDeltaCandidates = `
 SELECT c.tradingsymbol, c.strike_price, oc.open
 FROM lab.option_contracts AS c
 JOIN lab.option_expiry AS e ON e.id = c.expiry_id
 JOIN lab.option_candles AS oc ON oc.option_contract_id = c.id
 WHERE c.underlying_id = $1 AND e.underlying_id = $1
   AND e.expiry_date = $2::date AND c.option_type = $3
   AND oc.timeframe = '1m' AND oc.start_time = $4
 ORDER BY c.strike_price ASC, c.id ASC;
`

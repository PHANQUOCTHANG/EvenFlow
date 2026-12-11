-- heartbeat.lua -- Cap nhat moc giu cho khi client ket noi lai / gui heartbeat (EVF-58).
--
-- KEYS[1] = wr:{ev}:queue    ZSET
-- KEYS[2] = wr:{ev}:admitted ZSET
-- KEYS[3] = wr:{ev}:lobby    SET
-- KEYS[4] = wr:{ev}:hb       ZSET token -> grace_deadline_ms
-- KEYS[5] = wr:{ev}:dropped  SET
-- ARGV[1] = token
-- ARGV[2] = grace_deadline_ms
-- ARGV[3] = session_ttl_seconds
--
-- Tra ve: { state, rank, grace_deadline_ms }

local token    = ARGV[1]
local deadline = tonumber(ARGV[2])
local ttl      = tonumber(ARGV[3])

if redis.call('ZSCORE', KEYS[2], token) then
  redis.call('ZREM', KEYS[4], token)
  return { 'ADMITTED', 0, 0 }
end

if redis.call('SISMEMBER', KEYS[5], token) == 1 then
  return { 'DROPPED', -1, 0 }
end

local rank = redis.call('ZRANK', KEYS[1], token)
if rank then
  redis.call('ZADD', KEYS[4], deadline, token)
  redis.call('EXPIRE', KEYS[4], ttl)
  return { 'QUEUED', rank + 1, deadline }
end

if redis.call('SISMEMBER', KEYS[3], token) == 1 then
  redis.call('ZADD', KEYS[4], deadline, token)
  redis.call('EXPIRE', KEYS[4], ttl)
  return { 'LOBBY', -1, deadline }
end

return { 'UNKNOWN', -1, 0 }

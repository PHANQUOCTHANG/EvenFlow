-- sweep_dropped.lua -- Don cac phien da mat heartbeat qua 90s + 5 phut grace (EVF-58).
--
-- Chi leader hien tai moi duoc chay (fencing bang leader_epoch).
-- Khong dong vao nhung phien khong co mat trong wr:{ev}:hb (vd k6/smoke cu).
--
-- KEYS[1] = wr:{ev}:hb           ZSET token -> grace_deadline_ms
-- KEYS[2] = wr:{ev}:queue        ZSET
-- KEYS[3] = wr:{ev}:lobby        SET
-- KEYS[4] = wr:{ev}:admitted     ZSET
-- KEYS[5] = wr:{ev}:tok          HASH identity_id -> token
-- KEYS[6] = wr:{ev}:sess         HASH token -> json
-- KEYS[7] = wr:{ev}:dropped      SET
-- KEYS[8] = wr:{ev}:leader_epoch STRING
--
-- ARGV[1] = now_ms
-- ARGV[2] = limit
-- ARGV[3] = dropped_ttl_seconds
-- ARGV[4] = leader_epoch (fencing; <= 0 bo qua fencing trong test cuc bo)

local epoch = tonumber(ARGV[4])
if epoch > 0 and tonumber(redis.call('GET', KEYS[8]) or '0') ~= epoch then
  return redis.error_reply('FENCED')
end

local now     = tonumber(ARGV[1])
local limit   = tonumber(ARGV[2])
local d_ttl   = tonumber(ARGV[3])

local expired = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', now - 1, 'LIMIT', 0, limit)
if #expired == 0 then
  return 0
end

local dropped = 0
for _, tok in ipairs(expired) do
  redis.call('ZREM', KEYS[1], tok)
  -- Neu da duoc admit roi thi khong danh dau DROPPED.
  if not redis.call('ZSCORE', KEYS[4], tok) then
    local removed_q = redis.call('ZREM', KEYS[2], tok)
    local removed_l = redis.call('SREM', KEYS[3], tok)
    if removed_q == 1 or removed_l == 1 then
      local raw = redis.call('HGET', KEYS[6], tok)
      if raw then
        local identity = string.match(raw, '"identity":"([^"]+)"')
        if identity and redis.call('HGET', KEYS[5], identity) == tok then
          redis.call('HDEL', KEYS[5], identity)
        end
        redis.call('HDEL', KEYS[6], tok)
      end
      redis.call('SADD', KEYS[7], tok)
      redis.call('EXPIRE', KEYS[7], d_ttl)
      dropped = dropped + 1
    end
  end
end

return dropped

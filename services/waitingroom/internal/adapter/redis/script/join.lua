-- join.lua -- Ghi danh vao phong cho. O(1), mot round-trip, atomic.
--
-- Bat bien (BR-Q3): mot identity chi co DUNG MOT cho trong hang.
-- Goi lai tu tab/thiet bi khac phai tra ve DUNG token va rank cu.
--
-- Truoc T0 nguoi dung vao LOBBY (khong co so thu tu) de lottery tai T0 dam bao
-- cong bang (BR-Q1). Sau T0 nguoi dung duoc noi duoi FIFO (BR-Q2).
--
-- KEYS[1] = wr:{ev}:tok       HASH  identity_id -> token
-- KEYS[2] = wr:{ev}:lobby     SET   token  (truoc T0, khong thu tu)
-- KEYS[3] = wr:{ev}:queue     ZSET  token -> score (sau T0, FIFO)
-- KEYS[4] = wr:{ev}:seq       STR   bo dem tang dan
-- KEYS[5] = wr:{ev}:meta      HASH  sale_start_ms, shuffled
-- KEYS[6] = wr:{ev}:sess      HASH  token -> json(identity, state, joined_at, slow_lane)
-- KEYS[7] = wr:{ev}:admitted  ZSET  token -> expire_at_ms
-- KEYS[8] = wr:{ev}:slow      SET   token (tuy chon: danh dau khach lan cham shadow, EV-176)
--
-- ARGV[1] = identity_id
-- ARGV[2] = token moi (goi tao san, chi dung khi chua ton tai)
-- ARGV[3] = now_ms
-- ARGV[4] = session_ttl_seconds
-- ARGV[5] = slow_lane ("1" = lan cham shadow, mac dinh binh thuong)
--
-- Tra ve: { state, token, rank, is_new }
--   state: "LOBBY" | "QUEUED" | "ADMITTED" | "SOLD_OUT" (chi khi khach moi vao luc het ve han)
--   rank : -1 neu con trong LOBBY (chua co thu tu)

local identity     = ARGV[1]
local newtok       = ARGV[2]
local now          = tonumber(ARGV[3])
local ttl          = tonumber(ARGV[4])
local slow_lane    = ARGV[5] == '1'
local has_slow_key = KEYS[8] ~= nil and KEYS[8] ~= ''

-- 1. Idempotent: da co token thi tra lai nguyen trang thai cu.
local existing = redis.call('HGET', KEYS[1], identity)
if existing then
  local rank = redis.call('ZRANK', KEYS[3], existing)
  if rank then
    return { 'QUEUED', existing, rank + 1, 0 }
  end
  if redis.call('SISMEMBER', KEYS[2], existing) == 1 then
    return { 'LOBBY', existing, -1, 0 }
  end
  local exp = redis.call('ZSCORE', KEYS[7], existing)
  if exp and tonumber(exp) >= now then
    return { 'ADMITTED', existing, 0, 0 }
  end
  -- Token cu da het han suat mua (hoac da bi status.lua don di): tra token chet ve se lam client
  -- ket o UNKNOWN mai. Bo lien ket va cap token moi o CUOI hang -- het TTL thi khong duoc uu
  -- tien khi xep lai (BR-Q7).
  redis.call('HDEL', KEYS[1], identity)
  redis.call('ZREM', KEYS[7], existing)
  if has_slow_key then
    redis.call('SREM', KEYS[8], existing)
  end
end

-- 1b. Het ve han (EV-146): khong ghi danh them ai vao hang vo vong. Nguoi da co cho o tren van duoc tra
-- lai trang thai cu; nguoi moi nhan SOLD_OUT, khong co token.
if redis.call('HGET', KEYS[5], 'sold_out') == '1' then
  return { 'SOLD_OUT', '', -1, 0 }
end

-- 2. Chua co -> cap token moi.
local sale_start = tonumber(redis.call('HGET', KEYS[5], 'sale_start_ms') or '0')
local shuffled   = redis.call('HGET', KEYS[5], 'shuffled')

redis.call('HSET', KEYS[1], identity, newtok)
redis.call('EXPIRE', KEYS[1], ttl)

if slow_lane and has_slow_key then
  redis.call('SADD', KEYS[8], newtok)
  redis.call('EXPIRE', KEYS[8], ttl)
end

local state, rank

if now < sale_start and shuffled ~= '1' then
  -- Truoc T0: vao LOBBY, KHONG cap thu tu. Vao som khong co loi the (BR-Q1).
  -- Khach slow_lane van o LOBBY giong nguoi thuong (shadow); shuffle.lua se tach sau T0.
  redis.call('SADD', KEYS[2], newtok)
  redis.call('EXPIRE', KEYS[2], ttl)
  state, rank = 'LOBBY', -1
else
  -- Sau T0: noi duoi FIFO. Offset 1e12 giu nhom thuong sau lottery (BR-Q2);
  -- offset 3e12 dat nhom lan cham sau ca lottery lan FIFO thuong va slow-lane truoc T0.
  local seq = redis.call('INCR', KEYS[4])
  local offset = 1000000000000
  if slow_lane then
    offset = 3000000000000
  end
  redis.call('ZADD', KEYS[3], offset + seq, newtok)
  redis.call('EXPIRE', KEYS[3], ttl)
  state = 'QUEUED'
  rank = redis.call('ZRANK', KEYS[3], newtok) + 1
end

redis.call('HSET', KEYS[6], newtok,
  string.format('{"identity":"%s","state":"%s","joined_at":%d,"slow_lane":%s}', identity, state, now, slow_lane and 'true' or 'false'))
redis.call('EXPIRE', KEYS[6], ttl)

return { state, newtok, rank, 1 }

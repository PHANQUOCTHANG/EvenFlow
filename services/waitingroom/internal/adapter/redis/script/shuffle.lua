-- shuffle.lua -- Lottery tai T0 (BR-Q1).
--
-- Day la co che CONG BANG cot loi cua he thong: toan bo nguoi da vao LOBBY
-- truoc gio mo ban duoc xao tron NGAU NHIEN roi moi cap so thu tu.
--
-- Hai he qua quan trong:
--   1. Vao som 2 tieng hay 2 giay deu co co hoi nhu nhau -> triet tieu dong co
--      bot bam F5 va loi the duong truyen.
--   2. Khach co the hoan viec bam "vao hang" mot khoang ngau nhien 0..5s ma
--      khong thiet gi -> dinh tai tai giay T0 duoc trai phang (Tang 2, docs/02).
--
-- Chay DUNG MOT LAN moi su kien, boi admit controller da duoc bau lam leader.
-- Co ma 'shuffled' de chay lai la no-op an toan.
--
-- KEYS[1] = wr:{ev}:lobby         SET
-- KEYS[2] = wr:{ev}:queue         ZSET
-- KEYS[3] = wr:{ev}:meta          HASH
-- KEYS[4] = wr:{ev}:leader_epoch  STRING
-- KEYS[5] = wr:{ev}:slow          SET (tuy chon: danh dau khach lan cham shadow, EV-176)
-- ARGV[1] = random seed (lay tu server, KHONG dung math.randomseed mac dinh)
-- ARGV[2] = epoch cua leader goi
--
-- Tra ve: so token da duoc cap thu tu (0 neu da shuffle truoc do); loi 'FENCED' neu epoch da cu.
-- Co ma 'shuffled' nen doi leader giua chung khong bao gio lam lottery hai lan (BR-Q1).

if tonumber(redis.call('GET', KEYS[4]) or '0') ~= tonumber(ARGV[2]) then
  return redis.error_reply('FENCED')
end

if redis.call('HGET', KEYS[3], 'shuffled') == '1' then
  return 0
end

local members = redis.call('SMEMBERS', KEYS[1])
local n = #members
if n == 0 then
  redis.call('HSET', KEYS[3], 'shuffled', '1')
  return 0
end

local has_slow_key = KEYS[5] ~= nil and KEYS[5] ~= ''
local normal = {}
local slow   = {}
for i = 1, n do
  local tok = members[i]
  if has_slow_key and redis.call('SISMEMBER', KEYS[5], tok) == 1 then
    slow[#slow + 1] = tok
  else
    normal[#normal + 1] = tok
  end
end

math.randomseed(tonumber(ARGV[1]))

-- Fisher-Yates: moi hoan vi co xac suat bang nhau trong tung lan.
for i = #normal, 2, -1 do
  local j = math.random(i)
  normal[i], normal[j] = normal[j], normal[i]
end
for i = #slow, 2, -1 do
  local j = math.random(i)
  slow[i], slow[j] = slow[j], slow[i]
end

-- Cap score 1..M cho nhom thuong, 2e12+1..2e12+S cho nhom lan cham truoc T0.
-- Nguoi vao sau T0 dung offset 1e12 (thuong) va 3e12 (lan cham) trong join.lua (BR-Q2, EV-176).
local args = {}
for i = 1, #normal do
  args[#args + 1] = i
  args[#args + 1] = normal[i]
end
for i = 1, #slow do
  args[#args + 1] = 2000000000000 + i
  args[#args + 1] = slow[i]
end

-- Nap theo lo 1000 cap de tranh mot lenh qua lon.
local CHUNK = 2000
local i = 1
while i <= #args do
  local batch = {}
  for k = i, math.min(i + CHUNK - 1, #args) do
    batch[#batch + 1] = args[k]
  end
  redis.call('ZADD', KEYS[2], unpack(batch))
  i = i + CHUNK
end

redis.call('DEL', KEYS[1])
redis.call('HSET', KEYS[3], 'shuffled', '1')
redis.call('HSET', KEYS[3], 'lottery_size', n)

return n

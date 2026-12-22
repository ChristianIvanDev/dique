-- La misma cuenta que limite.Decidir, en un solo paso que ningún otro servidor puede interrumpir.
-- KEYS[1] cliente  ARGV: intervalo, ráfaga, costo y, solo en las pruebas, la hora en microsegundos
local intervalo, rafaga, costo = tonumber(ARGV[1]), tonumber(ARGV[2]), tonumber(ARGV[3])
local ahora = tonumber(ARGV[4])
if not ahora then
  -- La hora es la de Redis: da igual que los relojes de los servidores no coincidan.
  local t = redis.call('TIME')
  ahora = t[1] * 1000000 + t[2]
end

local base = math.max(tonumber(redis.call('GET', KEYS[1]) or 0), ahora)
local nueva = base + costo * intervalo
local borde = ahora + rafaga * intervalo
if nueva > borde then
  return {0, math.floor((borde - base) / intervalo), nueva - borde}
end
-- Cuando la presa está vacía, la llave ya no hace falta y Redis la borra sola.
redis.call('SET', KEYS[1], string.format('%.0f', nueva), 'PX', math.ceil((nueva - ahora) / 1000))
return {1, math.floor((borde - nueva) / intervalo), 0}

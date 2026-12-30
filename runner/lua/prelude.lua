-- What TI's Lua has besides the language itself. N holds the functions written in C (player.c).
local N = ...
local floor, type, tostring, tonumber = math.floor, type, tostring, tonumber
local setmetatable, getmetatable, pcall, pairs, ipairs, select, unpack = setmetatable, getmetatable, pcall, pairs, ipairs, select, unpack
local sub, byte, char, find, rep, format = string.sub, string.byte, string.char, string.find, string.rep, string.format
local insert, concat, sort, loadstring, setfenv = table.insert, table.concat, table.sort, loadstring, setfenv
local W, H = 318, 212

on = {}
_R = { IMG = N.images }

function class(parent)
  local c = {}
  if parent then for k, v in pairs(parent) do if type(k) == "string" and sub(k, 1, 2) == "__" then c[k] = v end end end
  c.__index = c
  return setmetatable(c, { __index = parent, __call = function(cls, ...)
    local o = setmetatable({}, cls)
    if o.init then o:init(...) end
    return o
  end })
end

function string.split(s, d)
  local out, at = {}, 1
  d = d or "%s+"
  while true do
    local a, b = find(s, d, at)
    if not a or b < a then break end
    out[#out + 1] = sub(s, at, a - 1)
    at = b + 1
  end
  out[#out + 1] = sub(s, at)
  return out
end
function string.uchar(...)
  local t = {}
  for i = 1, select("#", ...) do
    local c = select(i, ...)
    if c < 128 then t[i] = char(c)
    elseif c < 2048 then t[i] = char(192 + floor(c / 64), 128 + c % 64)
    elseif c < 65536 then t[i] = char(224 + floor(c / 4096), 128 + floor(c / 64) % 64, 128 + c % 64)
    else t[i] = char(240 + floor(c / 262144), 128 + floor(c / 4096) % 64, 128 + floor(c / 64) % 64, 128 + c % 64) end
  end
  return concat(t)
end
local function letters(s) local t = {} for c in string.gmatch(s, "[%z\1-\127\192-\255][\128-\191]*") do t[#t + 1] = c end return t end
function string.usub(s, a, b)
  local t = letters(s)
  a, b = a or 1, b or -1
  if a < 0 then a = #t + a + 1 end
  if b < 0 then b = #t + b + 1 end
  if a < 1 then a = 1 end
  if b > #t then b = #t end
  return a > b and "" or concat(t, "", a, b)
end
function string.ulen(s) return #letters(s) end

local window = {}
function window:width() return W end
function window:height() return H end
function window:invalidate() N.invalidate() end
function window:setFocus() return true end
function window:setPreferredSize() end
function window:setBackgroundColor(c) N.background(c) end
function window:getScrollHeight() return H end
function window:setScrollHeight() end
function window:displayInvalidatedRectangles() end
platform = { window = window, apilevel = "2.7", apiLevel = "2.7" }
function platform.hw() return 3 end
function platform.isColorDisplay() return true end
function platform.isDeviceModeRendering() return true end
function platform.isTabletModeRendering() return false end
function platform.getDeviceID() return "NspireTools" end
function platform.gc() return N.gc end
function platform.withGC(f, ...)
  local n, a = select("#", ...), { ... }
  a[n + 1] = N.gc
  local was = N.measure(true)
  local function back(ok, ...) N.measure(was) if not ok then error((...), 0) end return ... end
  return back(pcall(f, unpack(a, 1, n + 1)))
end
local handler
function platform.registerErrorHandler(f) handler = f end

timer = {}
function timer.start(s) N.timer(floor((s < .01 and .01 or s) * 1000 + .5)) end
function timer.stop() N.timer(0) end
timer.getMilliSecCounter = N.ms

cursor = { set = function(n) if n == "show" then N.cursor(true) elseif n == "hide" then N.cursor(false) end end, show = function() N.cursor(true) end, hide = function() N.cursor(false) end }
document = { markChanged = function() end }
locale = { name = function() return "en" end }
local clip = ""
clipboard = { addText = function(s) clip = tostring(s) end, getText = function() return clip end }

local vars = {}
var = {}
function var.store(n, v) vars[n] = v end
function var.recall(n) return vars[n] end
function var.recallStr(n) if vars[n] ~= nil then return tostring(vars[n]) end end
function var.recallAt(n, c, r) local t = vars[n] if type(t) == "table" then if r then t = t[r] return t and t[c] end return t[c] end return nil, "not a list" end
function var.storeAt(n, v, c, r)
  if type(vars[n]) ~= "table" then return "cannot store" end
  local t = vars[n]
  if r then t[r] = t[r] or {} t = t[r] end
  t[c] = v
end
function var.makeNumericList(n) vars[n] = {} end
function var.list() local t = {} for k in pairs(vars) do t[#t + 1] = k end sort(t) return t end
function var.monitor() return 0 end
function var.unmonitor() end

local mathenv = setmetatable({ ln = math.log, log = math.log10, ["√"] = math.sqrt }, { __index = math })
function math.eval(s)
  s = string.gsub(string.gsub(tostring(s), "\226\136\146", "-"), "√", "sqrt")
  s = string.gsub(s, "π", " pi ")
  local f = loadstring("return " .. s)
  if not f then return nil, "error" end
  setfenv(f, setmetatable({}, { __index = function(_, k) if vars[k] ~= nil then return vars[k] end return mathenv[k] end }))
  local ok, v = pcall(f)
  if ok then return v end
  return nil, "error"
end
math.evalStr = function(s) local v, e = math.eval(s) if v == nil then return nil, e end return tostring(v) end

image = { new = N.image, copy = function(i, ...) return i:copy(...) end, rotate = function(i, a) return i:rotate(a) end, width = function(i) return i:width() end, height = function(i) return i:height() end }

local colors = { black = 0, white = 0xFFFFFF, red = 0xFF0000, green = 0x00FF00, blue = 0x0000FF, yellow = 0xFFFF00, cyan = 0x00FFFF, magenta = 0xFF00FF, gray = 0x808080, darkgray = 0x404040, lightgray = 0xC0C0C0,
  orange = 0xFFA500, brown = 0xA52A2A, navy = 0x000080, pink = 0xFFC0CB, purple = 0x800080 }
function require(n)
  if n == "color" then color = colors return colors end
  error("this game needs TI's \"" .. tostring(n) .. "\" library, which the player does not have", 0)
end

-- TI's text box: enough for games that only touch it
D2Editor = {}
function D2Editor.newRichText()
  local text = ""
  local e = {}
  return setmetatable(e, { __index = function(_, k)
    if k == "getText" or k == "getExpression" then return function() return text, #text, #text end end
    if k == "setText" or k == "setExpression" then return function(s, t) text = tostring(t) return s end end
    if k == "hasFocus" or k == "isVisible" then return function() return false end end
    return function(s) return s end
  end })
end

-- the menu of the game, and leaving
local menu, tools, off = nil, {}, {}
toolpalette = {}
function toolpalette.register(t) tools = type(t) == "table" and t or {} off = {} end
function toolpalette.enable(a, b, yes) off[tostring(a) .. "\0" .. tostring(b)] = yes == false or nil return true end
function toolpalette.enableCut() end
toolpalette.enableCopy, toolpalette.enablePaste = toolpalette.enableCut, toolpalette.enableCut

local function top()
  local m = { title = "Menu", at = 1 }
  for _, box in ipairs(tools) do
    local items = { title = tostring(box[1]), at = 1, up = m }
    for i = 2, #box do
      local it = box[i]
      if type(it) == "table" and not off[tostring(box[1]) .. "\0" .. tostring(it[1])] then
        items[#items + 1] = { tostring(it[1]), run = function() if it[2] then it[2](box[1], it[1]) end end }
      end
    end
    if #items > 0 then m[#m + 1] = { tostring(box[1]), open = items } end
  end
  m[#m + 1] = { "Continue", run = function() end }
  m[#m + 1] = { "Start again", run = function() N.leave(true) end }
  m[#m + 1] = { "Leave", run = function() N.leave(false) end }
  return m
end
local ROWS = 9
local function drawmenu(gc)
  local n = math.min(#menu, ROWS)
  local first = math.max(1, math.min(menu.at - 4, #menu - ROWS + 1))
  local h = 22 + n * 19 + 4
  local x, y = 49, floor((H - h) / 2)
  gc:clipRect("reset")
  gc:setPen("thin", "smooth")
  gc:setColorRGB(0x20242C) gc:fillRect(x - 1, y - 1, 222, h + 2)
  gc:setColorRGB(0xF6F7F9) gc:fillRect(x, y + 22, 220, h - 22)
  gc:setFont("sansserif", "b", 10) gc:setColorRGB(0xFFFFFF) gc:drawString(menu.title, x + 8, y + 3, "top")
  gc:setFont("sansserif", "r", 10)
  for i = 0, n - 1 do
    local it = menu[first + i]
    if first + i == menu.at then gc:setColorRGB(0x1C6FD6) gc:fillRect(x + 2, y + 24 + i * 19, 216, 18) gc:setColorRGB(0xFFFFFF) else gc:setColorRGB(0x16181C) end
    gc:drawString((first + i) .. "  " .. it[1] .. (it.open and "  ▶" or ""), x + 8, y + 24 + i * 19, "top")
  end
end
local function pick(i)
  local it = menu[i]
  if not it then return end
  if it.open then menu = it.open else menu = nil it.run() end
  N.invalidate()
end
local function menukey(e, a)
  if e == "arrowKey" then
    if a == "up" then menu.at = (menu.at - 2) % #menu + 1 elseif a == "down" then menu.at = menu.at % #menu + 1
    elseif a == "right" then if menu[menu.at].open then return pick(menu.at) end elseif menu.up then menu = menu.up end
  elseif e == "enterKey" or e == "returnKey" or e == "mouseDown" then return pick(menu.at)
  elseif e == "escapeKey" then menu = menu.up
  elseif e == "contextMenu" or e == "menuKey" then menu = nil
  elseif e == "charIn" and tonumber(a) then return pick(tonumber(a)) end
  N.invalidate()
end

local function write(v, out, depth)
  local t = type(v)
  if t == "number" then out[#out + 1] = v ~= v and "0/0" or v == 1 / 0 and "1/0" or v == -1 / 0 and "-1/0" or format("%.17g", v)
  elseif t == "string" then out[#out + 1] = format("%q", v)
  elseif t == "boolean" then out[#out + 1] = tostring(v)
  elseif t == "table" and depth < 40 then
    out[#out + 1] = "{"
    for k, x in pairs(v) do
      local kt = type(k)
      if kt == "number" or kt == "string" or kt == "boolean" then out[#out + 1] = "[" write(k, out, depth + 1) out[#out + 1] = "]=" write(x, out, depth + 1) out[#out + 1] = "," end
    end
    out[#out + 1] = "}"
  else out[#out + 1] = "nil" end
end

local E = {}
local arrows = { left = "arrowLeft", right = "arrowRight", up = "arrowUp", down = "arrowDown" }
function E.event(e, ...)
  if menu and e ~= "paint" and e ~= "timer" and e ~= "mouseMove" and e ~= "mouseUp" then return menukey(e, ...) end
  if e == "menuKey" then menu = top() N.invalidate() return end
  if e == "arrowKey" then local f = on[arrows[(...)]] if f then return f() end end
  local f = on[e]
  if f then f(...) end
  if menu and e == "paint" then drawmenu((...)) end
end
function E.start(saved)
  local old = tonumber(string.match(tostring(platform.apilevel), "%d+")) == 1 or tonumber(string.match(tostring(platform.apiLevel), "%d+")) == 1
  local s
  if saved then
    local f = loadstring("return " .. saved)
    if f then setfenv(f, {}) local ok, v = pcall(f) if ok and type(v) == "table" then s = v end end
  end
  if s and type(s.v) == "table" then for k, v in pairs(s.v) do vars[k] = v end end
  if not old and on.construction then on.construction() end
  if s and s.d ~= nil and on.restore then on.restore(s.d) end
  if on.resize then on.resize(W, H) end
  if on.activate then on.activate() end
  if on.getFocus then on.getFocus() end
  if old and on.create then on.create() end
end
function E.save()
  local d
  if on.save then d = on.save() end
  if d == nil and next(vars) == nil then return end
  local out = {}
  write({ d = d, v = vars }, out, 0)
  return concat(out)
end
function E.failed(line, text, stack)
  if handler then local ok, go = pcall(handler, line, text, stack, "") return ok and go == true end
end
io, os, package, module, dofile, loadfile, debug, newproxy, print = nil, nil, nil, nil, nil, nil, nil, nil, function() end
return E

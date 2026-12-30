-- A ball you push with the arrow keys. Lua programs do not need Ndless.
platform.apilevel = "2.0"

local x, y = 160, 100
local vx, vy = 3, 2
local bounces = 0

function on.construction()
  timer.start(0.03)
end

function on.timer()
  local w, h = platform.window:width(), platform.window:height()
  x, y = x + vx, y + vy
  if x < 10 or x > w - 10 then
    vx = -vx
    x = math.max(10, math.min(w - 10, x))
    bounces = bounces + 1
  end
  if y < 10 or y > h - 10 then
    vy = -vy
    y = math.max(10, math.min(h - 10, y))
    bounces = bounces + 1
  end
  platform.window:invalidate()
end

function on.arrowKey(key)
  if key == "left" then vx = vx - 1 end
  if key == "right" then vx = vx + 1 end
  if key == "up" then vy = vy - 1 end
  if key == "down" then vy = vy + 1 end
end

function on.paint(gc)
  gc:setColorRGB(220, 40, 40)
  gc:fillArc(x - 10, y - 10, 20, 20, 0, 360)
  gc:setColorRGB(0, 0, 0)
  gc:drawString("Bounces: " .. bounces, 5, 5, "top")
end

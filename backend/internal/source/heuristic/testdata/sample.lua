-- Frame helpers.
local M = {}

--- Decodes bytes.
-- Returns a frame.
function M.decode(bytes, strict)
  local s = "end } {"
  if #bytes < 4 then
    return nil
  end
  for i = 1, #bytes do
    print(i)
  end
  return {}
end

function M:send(frame)
  return true
end

local function helper(x)
  return x
end

--[[ block
comment with function fake() end ]]
function global_fn() end

return M

-- InQuire's support for the SILE documents it writes (sile/inquire.lua,
-- copied into each document): styles as styles.toml has them, frames
-- that are not part of the flow, page frames, the master a page has, its
-- fields, and tables whose cells wrap.
inquire = { styles = { paragraph = {}, character = {}, table = {} }, sequence = {}, frames = {}, pageFrames = {},
  backgrounds = {}, lastPage = 0, mono = "Noto Sans Mono", skipLanguage = {} }
local cls = SILE.documentState.documentClass
local command = function (name, fn) cls:registerCommand(name, fn) end

-- a length as styles.toml writes one: 18pt, 0.5in, 2cm, 11 (points)
local function len (v)
  if v == nil or v == "" then return nil end
  if tonumber(v) then return SILE.types.measurement(tonumber(v), "pt") end
  return SU.cast("measurement", v)
end
local function pt (v)
  local l = len(v)
  return l and l:tonumber() or nil
end

-- a style's properties with those of the styles it is based on under
-- them; a paragraph style is based on Normal in the end
local function resolve (fam, name, seen)
  seen = seen or {}
  local s = inquire.styles[fam][name]
  if not s or seen[name] then return {} end
  seen[name] = true
  local base = s["based-on"]
  local out
  if base and base ~= "" then
    out = resolve(fam, base, seen)
  elseif fam == "paragraph" and name ~= "Normal" then
    out = resolve(fam, "Normal", seen)
  else
    out = {}
  end
  for k, v in pairs(s) do
    if k ~= "based-on" and k ~= "name" and k ~= "family" then out[k] = v end
  end
  return out
end
inquire.resolve = resolve

local function over (p, direct)
  local out = {}
  for k, v in pairs(p) do out[k] = v end
  for k, v in pairs(direct or {}) do out[k] = v end
  return out
end

local rtl = { ar = true, he = true, fa = true, ur = true, yi = true, ps = true, sd = true, ug = true, dv = true, ckb = true }
local function isRTL (p) return p.lang and rtl[(p.lang:match("^%a+") or ""):lower()] end

-- the \font options a style sets
local function fontOptions (p)
  local o = {}
  if p.mono == "true" then -- as InQuire sets it: over the font
    o.family = inquire.mono
  elseif p.font and p.font ~= "" then
    o.family = p.font
  end
  if p.size then o.size = len(p.size) end
  if p.bold == "true" then o.weight = 700 elseif p.bold == "false" then o.weight = 400 end
  if p.italic == "true" then o.style = "italic" elseif p.italic == "false" then o.style = "normal" end
  if p.lang and p.lang ~= "" then
    local l = p.lang:match("^%a+"):lower()
    if not inquire.skipLanguage[l] then o.language = l end
  end
  if isRTL(p) then o.direction = "RTL" end
  return o
end

-- what a span's style does: its font, colour, underline, strike
local function look (p, content)
  local fn = function () SILE.process(content) end
  if p.strike == "true" then
    local inner = fn
    fn = function () SILE.call("strikethrough", {}, inner) end
  end
  if p.underline == "true" then
    local inner = fn
    fn = function () SILE.call("underline", {}, inner) end
  end
  if p.color and p.color ~= "" then
    local inner = fn
    fn = function () SILE.call("color", { color = p.color }, inner) end
  end
  local o = fontOptions(p)
  if next(o) then
    SILE.call("font", o, fn)
  else
    fn()
  end
end

-- the line spacing of a paragraph's text: its line height, else its
-- leading times its size
local function baselineskip (p)
  local size = pt(p.size) or 11
  local lh = p["line-height"]
  if lh and lh ~= "" then
    local least = lh:match("^at%-least%s+(.+)$")
    if least then return math.max(pt(least), size * 1.2) end
    local pct = lh:match("^([%d.]+)%%$")
    if pct then return size * 1.2 * tonumber(pct) / 100 end
    return pt(lh)
  end
  return size * (tonumber(p.leading) or 1.2)
end

-- settings sets a paragraph's settings from its style
local function settings (p)
  local S, node = SILE.settings, SILE.types.node
  S:set("document.baselineskip", node.vglue(SILE.types.length(baselineskip(p))))
  S:set("document.parskip", node.vglue(len(p["space-after"]) or SILE.types.length(0)))
  -- the indents are from where the text is (a list's item, a quote)
  local function width (k)
    local g = S:get(k)
    return g and g.width and g.width.length or SILE.types.length(0)
  end
  local lskip = width("document.lskip") + (len(p["indent-left"]) or SILE.types.length(0))
  local rskip = width("document.rskip") + (len(p["indent-right"]) or SILE.types.length(0))
  S:set("document.parindent", node.glue(len(p["indent-first"]) or SILE.types.length(0)))
  S:set("current.parindent", nil)
  local align = p.align or (isRTL(p) and "right") or "left"
  if align == "center" then
    S:set("document.lskip", node.hfillglue(lskip))
    S:set("document.rskip", node.hfillglue(rskip))
  elseif align == "right" then
    S:set("document.lskip", node.hfillglue(lskip))
    S:set("document.rskip", node.glue(rskip))
  elseif align == "justify" then
    S:set("document.lskip", node.glue(lskip))
    S:set("document.rskip", node.glue(rskip))
  else
    S:set("document.lskip", node.glue(lskip))
    S:set("document.rskip", node.hfillglue(rskip))
  end
  if align == "justify" then
    S:set("typesetter.parfillskip", nil, false, true)
    S:set("document.spaceskip", nil)
  else
    S:set("typesetter.parfillskip", node.glue())
    S:set("document.spaceskip", SILE.types.length("1spc", 0, 0))
  end
end

-- para typesets a paragraph in a style, its own properties over it
function inquire.para (name, direct, content)
  local p = over(resolve("paragraph", name), direct)
  -- in a paragraph begun (a list's item after its bullet) it goes on
  if #SILE.typesetter.state.nodes == 0 then
    SILE.typesetter:leaveHmode()
    if p["page-break-before"] == "true" or (" " .. (p.class or "") .. " "):find(" PageBreak ") then
    SILE.call("supereject")
  end
    local before = len(p["space-before"])
    if before and before:tonumber() > 0 then SILE.typesetter:pushVglue(before) end
  end
  SILE.settings:temporarily(function ()
    settings(p)
    local o = fontOptions(p)
    SILE.call("font", o, function ()
      if p.color and p.color ~= "" and p.color ~= "#000000" then
        SILE.call("color", { color = p.color }, content)
      else
        SILE.process(content)
      end
    end)
    SILE.call("par")
  end)
  if p["keep-with-next"] == "true" then SILE.call("novbreak") end
end

-- \inquire:style[name=…, family=paragraph|character, …] declares a
-- style (styles.toml's properties); \style:Name{…} sets a paragraph in
-- it, \charstyle:Name{…} a span, the options their own properties
command("inquire:style", function (options, _)
  local fam = options.family or "paragraph"
  local name = SU.required(options, "name", "inquire:style")
  inquire.styles[fam][name] = options
  if fam == "table" then
    return -- kept for InQuire: SILE's tables are InQuire's own
  elseif fam == "character" then
    command("charstyle:" .. name, function (o, content)
      look(over(resolve("character", name), o), content)
    end)
  else
    command("style:" .. name, function (o, content) inquire.para(name, o, content) end)
  end
end)

-- \inquire:script[family=…]{…} is text in a script the usual fonts lack
command("inquire:script", function (options, content)
  SILE.call("font", { family = options.family }, content)
end)

-- \style[name=…]{…} and \charstyle[name=…]{…}: for names a command
-- cannot have
local function without (o, k)
  local out = {}
  for key, v in pairs(o) do
    if key ~= k then out[key] = v end
  end
  return out
end
command("style", function (o, content) inquire.para(o.name, without(o, "name"), content) end)
command("charstyle", function (o, content)
  look(over(resolve("character", o.name), without(o, "name")), content)
end)

-- \inquire:span[…]{…} is a span's own formatting
command("inquire:span", function (options, content) look(options, content) end)

-- a quote's text takes the Quote style (its indent, its font)
command("blockquote", function (_, content)
  local p = resolve("paragraph", "Quote")
  SILE.typesetter:leaveHmode()
  SILE.settings:temporarily(function ()
    settings(p)
    SILE.call("font", fontOptions(p), content)
    SILE.typesetter:leaveHmode()
  end)
end)

-- what InQuire keeps that SILE has no use for: \begin[type=inquire]{raw}
cls:registerRawHandler("inquire", function (_, _) end)

-- tracked changes and comments: accepted, or shown
command("inquire:insert", function (_, content)
  if inquire.showChanges then SILE.call("underline", {}, content) else SILE.process(content) end
end)
command("inquire:delete", function (_, content)
  if inquire.showChanges then SILE.call("strikethrough", {}, content) end
end)
command("inquire:mark", function (_, content) SILE.process(content) end)
command("inquire:comment", function (_, _) end)
-- a picture linked by URL: SILE reads pictures from files
command("inquire:linked-picture", function (_, _) end)

-- \inquire:div[class=…]{…} keeps a division's class
command("inquire:div", function (_, content) SILE.process(content) end)

-- the document's own settings are Normal's
function inquire.start ()
  local p = resolve("paragraph", "Normal")
  settings(p)
  local o = fontOptions(p)
  if o.family then SILE.settings:set("font.family", o.family) end
  if o.size then SILE.settings:set("font.size", o.size:tonumber()) end
  if o.weight then SILE.settings:set("font.weight", o.weight) end
  if o.style then SILE.settings:set("font.style", o.style) end
  inquire.pageStarts()
end

-- \inquire:start begins the text: page 1 on its master, Normal's settings
command("inquire:start", function (_, _)
  cls:switchMaster(inquire.masterOf(1))
  inquire.start()
end)

command("code", function (_, content) look({ font = inquire.mono }, content) end)
command("verbatim:font", function (options, content)
  local o = fontOptions(resolve("paragraph", "Code"))
  o.family = o.family or inquire.mono
  for k, v in pairs(options) do o[k] = v end
  SILE.call("font", o, content)
end)

-- fields: the page's number, the number of pages (known from the run
-- before: sile writes it beside the PDF), and the document's own
inquire.pagesFile = (SILE.masterFilename or "document") .. ".pages"
do
  local f = io.open(inquire.pagesFile)
  if f then
    inquire.pages = f:read("*n")
    f:close()
  end
end
local function page () return SILE.scratch.counters.folio.value end
command("inquire:field", function (options, content)
  if options.name == "page" then
    SILE.typesetter:typeset(tostring(page()))
  elseif options.name == "pages" then
    SILE.typesetter:typeset(tostring(inquire.pages or "?"))
  else
    SILE.process(content)
  end
end)
cls:registerHook("finish", function ()
  local f = io.open(inquire.pagesFile, "w")
  if f then
    f:write(tostring(page()))
    f:close()
  end
end)

-- \inquire:sequence[master=…, pages=…] is a run of pages on a master,
-- in order (pages left out: the rest); a page with frames of its own
-- has a master of its own, Master@n
command("inquire:sequence", function (options, _)
  table.insert(inquire.sequence, { master = options.master, pages = tonumber(options.pages) })
end)
function inquire.masterOf (n)
  local m, at = nil, 0
  for _, s in ipairs(inquire.sequence) do
    m = s.master
    if not s.pages then break end
    at = at + s.pages
    if n <= at then break end
  end
  m = m or "Normal"
  if SILE.scratch.masters[m .. "@" .. n] then return m .. "@" .. n end
  return m
end
local function base (m) return (m:gsub("@%d+$", "")) end

-- \inquire:background[master=…, color=…, image=…] fills a master's pages
command("inquire:background", function (options, _)
  inquire.backgrounds[options.master] = options
end)

-- \inquire:frame[master=…, name=…, x=…, y=…, w=…, h=…, background=…,
-- image=…, style=…]{text} is a frame of a master's that the text does
-- not flow into: a fill, a picture, fixed text (with fields)
command("inquire:frame", function (options, content)
  options.content = content
  inquire.frames[options.master] = inquire.frames[options.master] or {}
  table.insert(inquire.frames[options.master], options)
end)

-- \inquire:page-frame[page=…, name=…, x=…, y=…, w=…, h=…, background=…, padding=…]{…}
-- is a frame on one page (pages=all: on every page) with its own text
command("inquire:page-frame", function (options, content)
  options.content = content
  table.insert(inquire.pageFrames, options)
  inquire.lastPage = math.max(inquire.lastPage, tonumber(options.page) or 0)
end)

local function fill (f)
  local x, y, w, h = pt(f.x) or 0, pt(f.y) or 0, pt(f.w), pt(f.h)
  if f.background and f.background ~= "" then
    SILE.outputter:pushColor(SILE.types.color(f.background))
    SILE.outputter:drawRule(x, y, w, h)
    SILE.outputter:popColor()
  end
  if f.image and f.image ~= "" then
    local src = SILE.resolveFile(f.image)
    if src then SILE.outputter:drawImage(src, x, y, w, h) end
  end
end

local function onPage (f, n)
  if f.pages == "all" then return true end
  if f.pages == "after" then return n >= (tonumber(f.page) or 1) end
  return tonumber(f.page) == n
end

-- under the text of a page: its master's fills and pictures, its frames'
function inquire.pageStarts ()
  local n = page()
  local m = base(inquire.masterOf(n))
  local bg = inquire.backgrounds[m]
  if bg then
    local W, H = SILE.documentState.paperSize[1], SILE.documentState.paperSize[2]
    fill({ x = 0, y = 0, w = W, h = H, background = bg.color, image = bg.image })
  end
  for _, f in ipairs(inquire.frames[m] or {}) do fill(f) end
  for _, f in ipairs(inquire.pageFrames) do
    if onPage(f, n) then fill(f) end
  end
end

local function into (f, id)
  local t, r, b, l = 0, 0, 0, 0 -- padding=…: top, right, bottom, left
  if f.padding and f.padding ~= "" then
    local p = {}
    for v in f.padding:gmatch("%S+") do table.insert(p, pt(v) or 0) end
    t, r, b, l = p[1] or 0, p[2] or 0, p[3] or 0, p[4] or 0
  end
  SILE.newFrame({ id = id, left = pt(f.x) + l, top = pt(f.y) + t, width = pt(f.w) - l - r, height = pt(f.h) - t - b })
  SILE.call("typeset-into", { frame = id }, f.content)
end

-- over the text of a page, when it ends: fixed text and page frames
cls:registerHook("endpage", function ()
  local n = page()
  local m = base(inquire.masterOf(n))
  for _, f in ipairs(inquire.frames[m] or {}) do
    if f.content and #f.content > 0 then
      into(f, "inquire-fixed-" .. f.name)
    end
  end
  for _, f in ipairs(inquire.pageFrames) do
    if onPage(f, n) then into(f, "inquire-page-" .. f.name) end
  end
end)

-- each page takes its master
cls:registerHook("newpage", function ()
  local m = inquire.masterOf(page())
  if SILE.scratch.masters[m] then
    cls.pageTemplate = SILE.scratch.masters[m]
  end
  -- the fills are drawn once the page has its frames
end)
local initialFrame = cls.initialFrame
cls.initialFrame = function (self)
  local f = initialFrame(self)
  inquire.pageStarts()
  return f
end

-- \inquire:end makes the pages a frame is on when the text ends before
-- them
command("inquire:end", function (_, _)
  SILE.typesetter:leaveHmode()
  while page() < inquire.lastPage do
    SILE.call("hbox", {}, {})
    SILE.call("supereject")
    SILE.typesetter:leaveHmode()
  end
end)

-- tables: \inquire:table[cols="20 40 40", align="left center right"]
-- {\inquire:row[header=true]{\inquire:cell{…}…}…}, the columns' widths
-- shares of the line; cells wrap, a page may part the rows
local rows
local function cellBoxes (width, content, header, align)
  local q
  SILE.settings:temporarily(function ()
    local node = SILE.types.node
    SILE.settings:set("typesetter.breakwidth", SILE.types.length(width))
    SILE.settings:set("document.parindent", node.glue())
    SILE.settings:set("current.parindent", nil)
    SILE.settings:set("document.parskip", node.vglue())
    SILE.settings:set("typesetter.parfillskip", node.glue())
    if align == "center" then
      SILE.settings:set("document.lskip", node.hfillglue())
      SILE.settings:set("document.rskip", node.hfillglue())
    elseif align == "right" then
      SILE.settings:set("document.lskip", node.hfillglue())
      SILE.settings:set("document.rskip", node.glue())
    else
      SILE.settings:set("document.lskip", node.glue())
      SILE.settings:set("document.rskip", node.hfillglue())
    end
    SILE.typesetter:pushState()
    if header then
      SILE.call("font", { weight = 700 }, content)
    else
      SILE.process(content)
    end
    SILE.typesetter:leaveHmode(true)
    q = SILE.typesetter.state.outputQueue
    SILE.typesetter:popState()
  end)
  while #q > 0 and not q[#q].is_vbox do table.remove(q) end
  while #q > 0 and not q[1].is_vbox do table.remove(q, 1) end
  local h = 0
  for _, n in ipairs(q) do
    h = h + n.height:absolute():tonumber() + (n.depth and n.depth:absolute():tonumber() or 0)
  end
  return q, h
end

command("inquire:table", function (options, content)
  if options.id then
    SILE.typesetter:leaveHmode()
    SILE.call("pdf:destination", { name = options.id })
  end
  local shares, aligns = {}, {}
  for v in (options.cols or ""):gmatch("[%d.]+") do shares[#shares + 1] = tonumber(v) end
  for v in (options.align or ""):gmatch("%a+") do aligns[#aligns + 1] = v end
  local saved = rows
  rows = {}
  SILE.process(content)
  local mine = rows
  rows = saved
  SILE.typesetter:leaveHmode()
  SILE.call("smallskip")
  local pad, rule = 3, 0.5
  -- a table style of the table's classes: its border a grid round the cells
  local grid, gridColor
  for c in (options.class or ""):gmatch("%S+") do
    local ts = inquire.styles.table[c] and resolve("table", c)
    if ts then
      if ts.border and ts.border ~= "" then
        local w, col = ts.border:match("^(%S+)%s*(#%x+)")
        grid, gridColor = pt(w or ts.border) or 0.5, col
      end
      if ts["header-bold"] == "false" then options.plainHeader = true end
    end
  end
  local lw = SILE.typesetter.frame:getLineWidth():tonumber()
  local ncol = 0
  for _, r in ipairs(mine) do ncol = math.max(ncol, #r.cells) end
  local total = 0
  for i = 1, ncol do
    shares[i] = shares[i] or 1
    total = total + shares[i]
  end
  local widths = {}
  for i = 1, ncol do widths[i] = lw * shares[i] / total end
  for ri, r in ipairs(mine) do
    local cells, h = {}, 0
    for ci, c in ipairs(r.cells) do
      local q, ch = cellBoxes(widths[ci] - 2 * pad, c, r.header and not options.plainHeader, aligns[ci])
      cells[ci] = q
      h = math.max(h, ch)
    end
    h = h + 2 * pad
    local first = ri == 1
    -- the row is a line of its own holding one box, so that the page
    -- builder (and SILE's footnotes) treat it as any line
    SILE.settings:temporarily(function ()
      local node = SILE.types.node
      SILE.settings:set("document.parindent", node.glue())
      SILE.settings:set("current.parindent", nil)
      SILE.settings:set("document.lskip", node.glue())
      SILE.settings:set("document.rskip", node.glue())
      SILE.settings:set("typesetter.parfillskip", node.glue())
      SILE.settings:set("document.parskip", node.vglue())
      SILE.settings:set("document.baselineskip", node.vglue(SILE.types.length(0)))
      SILE.settings:set("document.lineskip", node.vglue(SILE.types.length(0)))
      SILE.typesetter:pushHbox({
        width = SILE.types.length(lw),
        height = SILE.types.length(h),
        depth = SILE.types.length(0),
        outputYourself = function (self, typesetter, _)
          local frame = typesetter.frame
          local x0, base = frame.state.cursorX:tonumber(), frame.state.cursorY:tonumber()
          local y0 = base - h
          local x = x0
          for ci = 1, ncol do
            local left = x + pad
            local cellFrame = setmetatable({ left = function () return SILE.types.length(left) end }, { __index = frame })
            local proxy = setmetatable({ frame = cellFrame }, { __index = typesetter })
            frame.state.cursorY = SILE.types.length(y0 + pad)
            frame.state.cursorX = SILE.types.length(left)
            for _, n in ipairs(cells[ci] or {}) do n:outputYourself(proxy, n) end
            x = x + widths[ci]
          end
          local w = x - x0
          if grid then
            if gridColor then SILE.outputter:pushColor(SILE.types.color(gridColor)) end
            if first then SILE.outputter:drawRule(x0, y0, w, grid) end
            SILE.outputter:drawRule(x0, base - grid, w, grid)
            local cx = x0
            for ci = 1, ncol + 1 do
              SILE.outputter:drawRule(math.min(cx, x0 + w - grid), y0, grid, h)
              cx = cx + (widths[ci] or 0)
            end
            if gridColor then SILE.outputter:popColor() end
          else
            if first then SILE.outputter:drawRule(x0, y0, w, rule) end
            SILE.outputter:drawRule(x0, base - rule / 2, w, (r.header and 2 or 1) * rule)
          end
          frame.state.cursorY = SILE.types.length(base)
          frame.state.cursorX = SILE.types.length(x0)
          frame:advanceWritingDirection(self.width)
        end,
      })
      SILE.typesetter:leaveHmode()
    end)
  end
  SILE.call("smallskip")
end)
command("inquire:row", function (options, content)
  rows[#rows + 1] = { header = options.header == "true", cells = {} }
  SILE.process(content)
end)
command("inquire:cell", function (_, content)
  local r = rows[#rows]
  r.cells[#r.cells + 1] = content
end)

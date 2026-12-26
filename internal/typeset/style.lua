-- What the styles need that LaTeX alone cannot do: headings, sections, number
-- columns, the drop cap and the layout of each look.
local stringify = pandoc.utils.stringify

local function latex(inlines)
  return (pandoc.write(pandoc.Pandoc({ pandoc.Plain(inlines) }), "latex"):gsub("\n+$", ""))
end

local function raw(s) return pandoc.RawBlock("latex", s) end

-- A column holds numbers when every body cell that is not empty is one.
local function numeric(tbl, i)
  local found = false
  for _, body in ipairs(tbl.bodies) do
    for _, row in ipairs(body.body) do
      local cell = row.cells[i]
      local text = cell and stringify(cell.contents) or ""
      if text ~= "" then
        if not text:match("^[%s%$%+%-−~]*%d[%d%s.,]*[%%$€]?$") then return false end
        found = true
      end
    end
  end
  return found
end

local function alignNumbers(tbl)
  for i, spec in ipairs(tbl.colspecs) do
    if spec[1] == "AlignDefault" and numeric(tbl, i) then spec[1] = "AlignRight" end
  end
  return tbl
end

-- A table with a full grid, for the manual.
local function ruled(tbl, env, full)
  local cols, wide = {}, false
  for _, spec in ipairs(tbl.colspecs) do
    if type(spec[2]) == "number" and spec[2] > 0 then wide = true end
  end
  for i, spec in ipairs(tbl.colspecs) do
    local align = spec[1] == "AlignRight" and "r" or spec[1] == "AlignCenter" and "c" or "l"
    if wide then
      local w = (type(spec[2]) == "number" and spec[2] > 0) and spec[2] or 1 / #tbl.colspecs
      local ragged = align == "r" and "\\raggedleft" or align == "c" and "\\centering" or "\\raggedright"
      align = string.format(">{%s\\arraybackslash}p{\\dimexpr %.3f\\linewidth-2\\tabcolsep-1pt\\relax}", ragged, w)
    end
    cols[i] = align
  end
  local bar = full and "|" or ""
  local open = (full and "{\\ttfamily\\small" or "{\\small") .. "\\begin{" .. env .. "}{" .. bar .. table.concat(cols, bar) .. bar .. "}"
  local out = { open .. (full and "\\hline" or "\\toprule") }
  local line = full and "\\\\\\hline" or "\\\\"
  local function row(r, head)
    local cells = {}
    for _, cell in ipairs(r.cells) do
      local s = pandoc.write(pandoc.Pandoc(cell.contents), "latex"):gsub("\n+$", "")
      cells[#cells + 1] = head and ("\\bfseries " .. s) or s
    end
    out[#out + 1] = table.concat(cells, " & ") .. line
  end
  for _, r in ipairs(tbl.head.rows) do row(r, true) end
  if #tbl.head.rows > 0 then out[#out + 1] = env == "longtable" and "\\endhead" or (not full and "\\midrule" or "") end
  for _, body in ipairs(tbl.bodies) do
    for _, r in ipairs(body.body) do row(r) end
  end
  out[#out + 1] = (full and "" or "\\bottomrule") .. "\\end{" .. env .. "}}"
  return raw(table.concat(out, "\n"))
end

-- The first paragraph opens with a drop capital and a few small capitals.
local function dropCap(blocks)
  for _, b in ipairs(blocks) do
    if b.t == "Header" then
    elseif b.t == "RawBlock" then
    elseif b.t == "Para" then
      local first = b.content[1]
      if first and first.t == "Str" then
        local letter, rest = first.text:match("^([%z\1-\127\194-\244][\128-\191]*)(.*)$")
        if letter and (letter:match("%a") or letter:byte() > 127) then
          b.content[1] = pandoc.RawInline("latex",
            "\\lettrine[lines=2,nindent=0.3em]{" .. latex({ pandoc.Str(letter) }) .. "}{" .. latex({ pandoc.Str(rest) }) .. "}")
        end
      end
      return
    else
      return
    end
  end
end

function Pandoc(doc)
  local style = stringify(doc.meta.plstyle or "")
  local booklet = stringify(doc.meta.plbooklet or "") == "true"

  doc = doc:walk({ Table = alignNumbers })
  if style == "manual" then
    doc = doc:walk({ Table = function(t) return ruled(t, "longtable", true) end })
  end
  doc = doc:walk({ HorizontalRule = function() return raw("\\plrule") end })

  local top = 7
  for _, b in ipairs(doc.blocks) do
    if b.t == "Header" and b.level < top then top = b.level end
  end

  local out, numbers, boxed, paragraph, columns = pandoc.List(), {}, false, 0, false
  local callout = 0 -- how deep in callouts, whose paragraphs have no number
  local twoColumns = style == "journal" and not booklet
  local function openColumns()
    if twoColumns and not columns then out:insert(raw("\\begin{multicols}{2}")); columns = true end
  end
  local function closeColumns()
    if columns then out:insert(raw("\\end{multicols}")); columns = false end
  end

  -- A footnote cannot sit inside a heading that is put in capitals, boxed or
  -- underlined: it moves to the end of the text that follows.
  local notes = pandoc.List()
  local function takeNotes(header)
    header.content = header.content:walk({ Note = function(n) notes:insert(n); return {} end })
  end
  local function placeNotes(b)
    if #notes > 0 and b.t == "Para" then
      b.content:extend(notes)
      notes = pandoc.List()
    end
  end
  local boxes = 0 -- not into a callout
  for _, b in ipairs(doc.blocks) do
    if b.t == "RawBlock" then
      if b.text:match("^\\begin{pl[cw]") then boxes = boxes + 1 end
      if b.text:match("^\\end{pl[cw]") then boxes = boxes - 1 end
    end
    if b.t == "Header" then takeNotes(b) elseif b.t == "Para" and boxes == 0 then placeNotes(b) end
  end
  if #notes > 0 then doc.blocks:insert(pandoc.Para(notes)) end

  if style == "book" then dropCap(doc.blocks) end

  for _, b in ipairs(doc.blocks) do
    -- The title and the properties under it span the page.
    local isTitle = b.t == "RawBlock" and (b.text:find("\\pltitle{", 1, true) or b.text:find("% plprops", 1, true))
    local closing = false -- the end of a box belongs inside it
    if b.t == "RawBlock" then
      if b.text:match("^\\begin{pl[cw]") then
        if callout == 0 then openColumns() end -- the whole box is in a column
        callout = callout + 1
      end
      if b.text:match("^\\end{pl[cw]") then callout, closing = callout - 1, true end
    end
    if isTitle then
      out:insert(b)
    elseif callout > 0 or closing then
      -- Inside a box nothing may start a section or leave the columns.
      if b.t == "Header" then
        b = raw("\\plhead{2}{" .. latex(b.content) .. "}")
      elseif twoColumns then
        b = pandoc.Blocks({ b }):walk({ Table = function(t) return ruled(t, "tabular", false) end })[1]
      end
      out:insert(b)
    elseif b.t == "Header" then
      local level = b.level - top + 1
      local text = latex(b.content)
      -- A heading is not left alone at the foot of a page.
      if style ~= "journal" then out:insert(raw("\\Needspace{5\\baselineskip}")) end
      if style == "manual" then
        numbers[level] = (numbers[level] or 0) + 1
        for i = level + 1, 6 do numbers[i] = nil end
        local n = {}
        for i = 1, level do n[#n + 1] = tostring(numbers[i] or 1) end
        local label = table.concat(n, ".") .. " " .. text
        if level == 1 then
          if boxed then out:insert(raw("\\end{plsection}")) end
          out:insert(raw("\\begin{plsection}{" .. label .. "}"))
          boxed = true
        else
          out:insert(raw("\\plhead{" .. level .. "}{" .. label .. "}"))
        end
      else
        openColumns()
        out:insert(raw("\\plhead{" .. level .. "}{" .. text .. "}"))
      end
    elseif style == "journal" and b.t == "Table" then
      closeColumns() -- a table spans the page
      out:insert(b)
    else
      openColumns()
      if style == "journal" and b.t == "Para" then
        if #b.content == 1 and b.content[1].t == "Math" and b.content[1].mathtype == "DisplayMath" then
          b = raw("\\begin{equation}" .. b.content[1].text .. "\\end{equation}")
        elseif b.content[1].t ~= "Image" then
          paragraph = paragraph + 1
          b.content:insert(1, pandoc.RawInline("latex", "\\S\\,\\nolinebreak " .. paragraph .. ".\\enspace{}"))
        end
      end
      -- Two columns cannot hold a table that breaks across pages, as one in a
      -- list or a quote would be.
      if twoColumns then
        b = pandoc.Blocks({ b }):walk({ Table = function(t) return ruled(t, "tabular", false) end })[1]
      end
      out:insert(b)
    end
  end
  closeColumns()
  if boxed then out:insert(raw("\\end{plsection}")) end

  -- Wide tables and pictures of the margin style span both columns.
  if style == "margin" and not booklet then
    out = pandoc.Blocks(out):walk({
      Table = function(t)
        return { raw("\\begingroup\\addtolength{\\linewidth}{54mm}\\setlength{\\LTleft}{0pt}\\setlength{\\LTright}{-54mm}"), t, raw("\\endgroup") }
      end,
    })
  end
  doc.blocks = out
  return doc
end

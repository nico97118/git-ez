// Render the ANSI cursor movements and styles used by the recorded demos.
function renderCast(events, time, limit, colors) {
  let lines = [[]];
  let row = 0;
  let col = 0;
  let color = "";
  let bold = false;
  const output = events
    .slice(0, limit + 1)
    .filter(([timestamp, type]) => timestamp <= time && type === "o")
    .map(([, , text]) => text)
    .join("");
  const escape = (text) =>
    text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

  function palette(index) {
    if (index < 16) return colors[30 + (index % 8)];
    if (index >= 232) {
      const gray = 8 + (index - 232) * 10;
      return `rgb(${gray},${gray},${gray})`;
    }
    const value = index - 16;
    const steps = [0, 95, 135, 175, 215, 255];
    return `rgb(${steps[Math.floor(value / 36)]},${steps[Math.floor(value / 6) % 6]},${steps[value % 6]})`;
  }

  for (let i = 0; i < output.length; i++) {
    const character = output[i];
    if (character === "\x1b") {
      const osc = output.slice(i).match(/^\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/);
      if (osc) {
        i += osc[0].length - 1;
        continue;
      }
      const sequence = output.slice(i).match(/^\x1b(?:\[([0-?]*)([ -/]*)([@-~])|[=>])/);
      if (!sequence) continue;
      i += sequence[0].length - 1;
      const [, parameters, intermediate, command] = sequence;
      if (!command || intermediate || !/^[0-9;]*$/.test(parameters)) continue;
      const values = parameters.split(";").map(Number);
      const distance = values[0] || 1;
      switch (command) {
        case "m":
          for (let index = 0; index < values.length; index++) {
            const value = values[index];
            if (value === 38 && values[index + 1] === 5 && index + 2 < values.length) {
              color = palette(values[index + 2]);
              index += 2;
            } else if (value === 38 && values[index + 1] === 2 && index + 4 < values.length) {
              color = `rgb(${values[index + 2]},${values[index + 3]},${values[index + 4]})`;
              index += 4;
            } else if (value === 0) {
              color = "";
              bold = false;
            } else if (value === 1) bold = true;
            else if (value === 22) bold = false;
            else if (value === 39) color = "";
            else if (colors[value]) color = colors[value];
          }
          break;
        case "A":
          row = Math.max(0, row - distance);
          break;
        case "B":
          row += distance;
          break;
        case "C":
          col += distance;
          break;
        case "D":
          col = Math.max(0, col - distance);
          break;
        case "J":
          if (values[0] === 0) {
            lines.length = row + 1;
            if (lines[row]) lines[row].length = Math.min(col, lines[row].length);
          }
          break;
        case "K":
          if (values[0] === 2) lines[row] = [];
          else if (values[0] === 0 && lines[row]) {
            lines[row].length = Math.min(col, lines[row].length);
          }
          break;
      }
      continue;
    }
    if (character === "\r") col = 0;
    else if (character === "\n") {
      row++;
      lines[row] ??= [];
    } else if (character === "\b") col = Math.max(0, col - 1);
    else if (character === "\t") col += 8 - (col % 8);
    else if (character >= " ") {
      lines[row] ??= [];
      lines[row][col++] = { character, color, bold };
    }
  }

  return lines
    .map((line) => Array.from(line, (cell) => {
      if (!cell) return " ";
      const css = `color:${cell.color || "#E6EDF3"};font-weight:${cell.bold ? 700 : 400}`;
      return `<span style="${css}">${escape(cell.character)}</span>`;
    }).join(""))
    .join("\n");
}

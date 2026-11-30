function formatFen(value) {
  if (!/^-?\d+$/.test(value)) {
    throw new Error("金额必须是整数分");
  }

  const negative = value.startsWith("-");
  const digits = (negative ? value.slice(1) : value).padStart(3, "0");
  const yuan = digits.slice(0, -2).replace(/^0+(?=\d)/, "");

  return `${negative ? "-" : ""}${yuan}.${digits.slice(-2)}`;
}

function yuanToFen(value) {
  const matched = /^(0|[1-9]\d{0,15})(?:\.(\d{1,2}))?$/.exec(
    String(value).trim(),
  );
  if (!matched) {
    throw new Error("请输入最多两位小数的金额");
  }

  const digits = `${matched[1]}${(matched[2] || "").padEnd(2, "0")}`;

  return digits.replace(/^0+(?=\d)/, "");
}

function addUnsignedFen(left, right) {
  if (!/^\d+$/.test(left) || !/^\d+$/.test(right)) {
    throw new Error("金额必须是整数分");
  }

  const width = Math.max(left.length, right.length);
  const a = left.padStart(width, "0");
  const b = right.padStart(width, "0");
  let sum = "";
  let carry = 0;
  for (let index = width - 1; index >= 0; index--) {
    const digit = a.charCodeAt(index) - 48 + (b.charCodeAt(index) - 48) + carry;
    sum = `${digit % 10}${sum}`;
    carry = digit >= 10 ? 1 : 0;
  }

  return ((carry ? "1" : "") + sum).replace(/^0+(?=\d)/, "");
}

function doubleFen(value) {
  const negative = value.startsWith("-");
  const digits = negative ? value.slice(1) : value;
  const doubled = addUnsignedFen(digits, digits);
  return negative && doubled !== "0" ? `-${doubled}` : doubled;
}

module.exports = { addUnsignedFen, doubleFen, formatFen, yuanToFen };

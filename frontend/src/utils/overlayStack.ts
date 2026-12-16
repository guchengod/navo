export type OverlayToken = symbol;

const stack: OverlayToken[] = [];

export function pushOverlay(token: OverlayToken) {
  stack.push(token);
}

export function popOverlay(token: OverlayToken) {
  const index = stack.lastIndexOf(token);
  if (index !== -1) stack.splice(index, 1);
}

export function isTopOverlay(token: OverlayToken) {
  return stack.length > 0 && stack[stack.length - 1] === token;
}

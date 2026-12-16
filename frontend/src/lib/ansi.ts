// Minimal ANSI SGR parser: 16 colours, 256-colour palette and truecolor.
// Returns HTML-escaped spans; input is escaped first, so log content can
// never inject markup.

function esc(s: string): string {
	return s
		.replace(/&/g, '&amp;')
		.replace(/</g, '&lt;')
		.replace(/>/g, '&gt;')
		.replace(/"/g, '&quot;');
}

const BASE16 = [
	'#000000',
	'#aa0000',
	'#00aa00',
	'#aa5500',
	'#0000aa',
	'#aa00aa',
	'#00aaaa',
	'#aaaaaa',
	'#555555',
	'#ff5555',
	'#55ff55',
	'#ffff55',
	'#5555ff',
	'#ff55ff',
	'#55ffff',
	'#ffffff'
];

function color256(n: number): string {
	if (n < 8) return BASE16[n];
	if (n < 16) return BASE16[n];
	if (n < 232) {
		const i = n - 16;
		const r = Math.floor(i / 36);
		const g = Math.floor((i % 36) / 6);
		const b = i % 6;
		const v = (c: number) => (c === 0 ? 0 : 55 + c * 40);
		return `rgb(${v(r)},${v(g)},${v(b)})`;
	}
	const g = 8 + (n - 232) * 10;
	return `rgb(${g},${g},${g})`;
}

export function ansiToHtml(input: string): string {
	let out = '';
	let fg: string | null = null;
	let bg: string | null = null;
	let bold = false;
	let open = false;
	const close = () => {
		if (open) {
			out += '</span>';
			open = false;
		}
	};
	const openSpan = () => {
		close();
		const styles: string[] = [];
		if (fg) styles.push(`color:${fg}`);
		if (bg) styles.push(`background-color:${bg}`);
		if (bold) styles.push('font-weight:700');
		if (styles.length) {
			out += `<span style="${styles.join(';')}">`;
			open = true;
		}
	};

	const re = /\x1b\[([0-9;]*)m/g;
	let last = 0;
	let m: RegExpExecArray | null;
	while ((m = re.exec(input)) !== null) {
		out += esc(input.slice(last, m.index));
		const params = m[1] === '' ? [0] : m[1].split(';').map((x) => parseInt(x || '0', 10));
		for (let i = 0; i < params.length; i++) {
			const p = params[i];
			if (p === 0) {
				fg = bg = null;
				bold = false;
			} else if (p === 1) bold = true;
			else if (p === 22) bold = false;
			else if (p === 39) fg = null;
			else if (p === 49) bg = null;
			else if (p >= 30 && p <= 37) fg = BASE16[p - 30];
			else if (p >= 90 && p <= 97) fg = BASE16[p - 90 + 8];
			else if (p >= 40 && p <= 47) bg = BASE16[p - 40];
			else if (p >= 100 && p <= 107) bg = BASE16[p - 100 + 8];
			else if (p === 38 || p === 48) {
				const mode = params[i + 1];
				if (mode === 5) {
					const c = color256(params[i + 2]);
					if (p === 38) fg = c;
					else bg = c;
					i += 2;
				} else if (mode === 2) {
					const c = `rgb(${params[i + 2]},${params[i + 3]},${params[i + 4]})`;
					if (p === 38) fg = c;
					else bg = c;
					i += 4;
				}
			}
		}
		openSpan();
		last = m.index + m[0].length;
	}
	out += esc(input.slice(last));
	close();
	return out;
}

/** True when the line looks like a JSON object/array (click to pretty-print). */
export function tryParseJson(line: string): unknown | null {
	const t = line.trim();
	if (!t.startsWith('{') && !t.startsWith('[')) return null;
	try {
		return JSON.parse(t);
	} catch {
		return null;
	}
}

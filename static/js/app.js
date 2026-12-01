// App-wide JavaScript. Kept in a static file (no inline scripts or inline
// event handlers) so the Content-Security-Policy can use script-src 'self'.
//
// Loaded synchronously in <head> so the saved theme is applied before the
// first paint; everything touching the DOM waits for DOMContentLoaded.
(function () {
	'use strict';

	function readTheme() {
		try {
			return localStorage.getItem('theme') === 'dark' ? 'dark' : 'light';
		} catch (e) {
			return 'light';
		}
	}

	function saveTheme(theme) {
		try {
			localStorage.setItem('theme', theme);
		} catch (e) {
			// storage unavailable (private mode etc.) – theme just won't persist
		}
	}

	document.documentElement.setAttribute('data-theme', readTheme());

	function initThemeToggle() {
		var btn = document.getElementById('theme-toggle');
		if (!btn) return;
		btn.addEventListener('click', function () {
			var html = document.documentElement;
			var next = html.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
			html.setAttribute('data-theme', next);
			saveTheme(next);
		});
	}

	function markActiveNav() {
		var path = window.location.pathname;
		document.querySelectorAll('.nav-item').forEach(function (el) {
			var href = el.getAttribute('href');
			if (href === '/' ? path === '/' : path.startsWith(href)) {
				el.classList.add('nav-item--active');
			}
		});
	}

	// Round form: rebuild the per-hole score inputs when 9/18 holes is chosen.
	// Inputs are always named hole_1..hole_N; labels show the real hole number.
	function buildScoreInputs(container, count, first) {
		var grid = document.createElement('div');
		grid.className = 'score-grid';
		for (var i = 1; i <= count; i++) {
			var cell = document.createElement('div');
			cell.className = 'score-cell';

			var label = document.createElement('label');
			label.className = 'score-label';
			label.textContent = 'L' + (first + i - 1);

			var input = document.createElement('input');
			input.className = 'score-input';
			input.type = 'number';
			input.name = 'hole_' + i;
			input.min = '1';
			input.max = '15';
			input.required = true;

			cell.appendChild(label);
			cell.appendChild(input);
			grid.appendChild(cell);
		}
		container.replaceChildren(grid);
	}

	function initRoundForm() {
		var container = document.getElementById('score-inputs');
		if (!container) return;
		var nineGroup = document.getElementById('nine-group');

		function firstHole() {
			var back = document.querySelector('input[name="nine"][value="back"]');
			return back && back.checked ? 10 : 1;
		}
		function isNine() {
			var nine = document.querySelector('input[name="holes_played"][value="9"]');
			return nine && nine.checked;
		}

		document.querySelectorAll('input[name="holes_played"]').forEach(function (radio) {
			radio.addEventListener('change', function () {
				if (nineGroup) nineGroup.hidden = !isNine();
				buildScoreInputs(container, isNine() ? 9 : 18, isNine() ? firstHole() : 1);
			});
		});
		// Switching front/back only relabels, so entered scores are kept.
		document.querySelectorAll('input[name="nine"]').forEach(function (radio) {
			radio.addEventListener('change', function () {
				var first = firstHole();
				container.querySelectorAll('.score-label').forEach(function (label, i) {
					label.textContent = 'L' + (first + i);
				});
			});
		});
	}

	// Holes form: keep the par subtotal of each nine in sync with the inputs.
	function initParSums() {
		document.querySelectorAll('[data-par-sum]').forEach(function (out) {
			var table = out.closest('table');
			var inputs = table.querySelectorAll('input[name^="par_"]');
			function update() {
				var total = 0;
				inputs.forEach(function (input) {
					total += parseInt(input.value, 10) || 0;
				});
				out.textContent = total;
			}
			inputs.forEach(function (input) {
				input.addEventListener('input', update);
			});
		});
	}

	// Forms with data-confirm ask before submitting (delete actions).
	function initConfirmForms() {
		document.querySelectorAll('form[data-confirm]').forEach(function (form) {
			form.addEventListener('submit', function (e) {
				if (!window.confirm(form.getAttribute('data-confirm'))) {
					e.preventDefault();
				}
			});
		});
	}

	document.addEventListener('DOMContentLoaded', function () {
		initThemeToggle();
		markActiveNav();
		initRoundForm();
		initParSums();
		initConfirmForms();
	});
})();

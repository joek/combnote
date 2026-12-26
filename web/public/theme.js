// Runs before the page is drawn, so that it does not flash in the wrong colours.
// The key and the values are also used in src/ui/theme.ts.
document.documentElement.dataset.theme = localStorage.getItem('beekeeper.theme') ?? 'auto'

"""Export the browser-only dashboard to a new, empty static directory."""
from pathlib import Path
import argparse
import shutil

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--output', type=Path, default=root / 'dist')
args = parser.parse_args()
args.output.mkdir(parents=True, exist_ok=True)
if any(args.output.iterdir()):
    raise SystemExit('Use a new, empty output directory')
assert (root / 'web/snapshot.json').read_bytes() == (root / 'internal/demo/snapshot.json').read_bytes()
for name in ('index.html', 'styles.css', 'app.mjs', 'model.mjs', 'live.mjs', 'architecture.mjs', 'implementation.mjs', 'snapshot.json'):
    shutil.copyfile(root / 'web' / name, args.output / name)
shutil.copytree(root / 'web/assets', args.output / 'assets')
script = args.output / 'app.mjs'
script.write_text(script.read_text().replace("const backend=new URLSearchParams(location.search).get('backend')==='1';", 'const backend=false; // Public showcase never connects to a provisioning API.'))
print(f'Exported static modules and public evidence assets to {args.output}')

"""Export the browser-only dashboard to a new, empty static directory."""
from pathlib import Path
import argparse
import shutil
import hashlib

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--output', type=Path, default=root / 'dist')
args = parser.parse_args()
args.output.mkdir(parents=True, exist_ok=True)
if any(args.output.iterdir()):
    raise SystemExit('Use a new, empty output directory')
assert (root / 'web/snapshot.json').read_bytes() == (root / 'internal/demo/snapshot.json').read_bytes()
for name in ('index.html', 'styles.css', 'app.mjs', 'model.mjs', 'live.mjs', 'architecture.mjs', 'implementation.mjs', 'hardware.mjs', 'hardware-model.mjs', 'snapshot.json'):
    shutil.copyfile(root / 'web' / name, args.output / name)
shutil.copytree(root / 'web/assets', args.output / 'assets')
script = args.output / 'app.mjs'
script.write_text(script.read_text().replace("const backend=new URLSearchParams(location.search).get('backend')==='1';", 'const backend=false; // Public showcase never connects to a provisioning API.'))
# Content-addressed entry points prevent stale browser/CDN module caches after
# updating a buildless Site. Keep logical copies for source inspection.
modules = [name for name in ('model.mjs', 'live.mjs', 'architecture.mjs', 'implementation.mjs', 'hardware-model.mjs', 'hardware.mjs')]
module_names = {}
for name in modules:
    text = (args.output / name).read_text()
    for dependency, fingerprint in module_names.items():
        text = text.replace('./' + dependency, './' + fingerprint)
    data = text.encode()
    hashed = name.replace('.mjs', '-' + hashlib.sha256(data).hexdigest()[:12] + '.mjs')
    module_names[name] = hashed
    (args.output / hashed).write_bytes(data)
entry = script.read_text()
for name, hashed in module_names.items():
    entry = entry.replace('./' + name, './' + hashed)
entry_name = 'app-' + hashlib.sha256(entry.encode()).hexdigest()[:12] + '.mjs'
(args.output / entry_name).write_text(entry)
css = (args.output / 'styles.css').read_bytes()
css_name = 'styles-' + hashlib.sha256(css).hexdigest()[:12] + '.css'
(args.output / css_name).write_bytes(css)
index = args.output / 'index.html'
index.write_text(index.read_text().replace('./app.mjs', './' + entry_name).replace('./styles.css', './' + css_name))
print(f'Exported fingerprinted static modules and public evidence assets to {args.output}')

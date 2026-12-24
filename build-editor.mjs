import { readFileSync, writeFileSync } from 'node:fs'

// Load dependencies before their grammars, e.g. C before C++.
const components = [
  'core', 'markup', 'css', 'clike', 'javascript', 'bash', 'c', 'cpp', 'docker',
  'go', 'ini', 'java', 'json', 'lua', 'markdown', 'nginx', 'powershell',
  'python', 'ruby', 'rust', 'sql', 'hcl', 'toml', 'typescript', 'yaml'
]
const source = components.map(name =>
  readFileSync(`node_modules/prismjs/components/prism-${name}.min.js`, 'utf8')
)
const license = readFileSync('node_modules/prismjs/LICENSE', 'utf8')
writeFileSync('static/prism.js', `/*! ${license} */\n` + source.join(';\n'))

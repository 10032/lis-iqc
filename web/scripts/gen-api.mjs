import { writeFileSync } from 'node:fs';
import { resolve } from 'node:path';

const url = process.env.OPENAPI_URL || 'http://127.0.0.1:18080/api/v2/openapi.json';
const outFile = resolve(import.meta.dirname, '../src/api/v2.d.ts');

function schemaToTS(s, indent = '      ') {
  if (!s || typeof s !== 'object') return 'unknown';
  if (s.$ref) {
    const name = s.$ref.split('/').pop();
    return `components['schemas']['${name}']`;
  }
  const nullable = s.nullable || (Array.isArray(s.type) && s.type.includes('null'));
  const baseType = Array.isArray(s.type) ? s.type.find((t) => t !== 'null') : s.type;

  let ts = 'unknown';
  if (Array.isArray(s.enum) && s.enum.length > 0) {
    ts = s.enum.map((v) => JSON.stringify(v)).join(' | ');
  } else if (baseType === 'string') {
    ts = 'string';
  } else if (baseType === 'integer' || baseType === 'number') {
    ts = 'number';
  } else if (baseType === 'boolean') {
    ts = 'boolean';
  } else if (baseType === 'array') {
    ts = `${schemaToTS(s.items, indent)}[]`;
  } else if (baseType === 'object' || s.properties) {
    const props = s.properties || {};
    const req = new Set(s.required || []);
    const entries = Object.entries(props);
    if (entries.length === 0) {
      ts = s.additionalProperties ? `Record<string, ${schemaToTS(s.additionalProperties, indent)}>` : 'Record<string, unknown>';
    } else {
      const nextIndent = indent + '  ';
      const lines = entries.map(([k, v]) => {
        const opt = req.has(k) ? '' : '?';
        const safeKey = /^[a-zA-Z_$][\w$]*$/.test(k) ? k : JSON.stringify(k);
        return `${nextIndent}${safeKey}${opt}: ${schemaToTS(v, nextIndent)};`;
      });
      ts = `{\n${lines.join('\n')}\n${indent}}`;
    }
  }
  return nullable ? `${ts} | null` : ts;
}

const resp = await fetch(url);
if (!resp.ok) throw new Error(`HTTP ${resp.status} fetching ${url}`);
const doc = await resp.json();
const schemas = doc?.components?.schemas || {};

const blocks = Object.entries(schemas)
  .sort(([a], [b]) => a.localeCompare(b))
  .map(([name, schema]) => {
    const safe = /^[a-zA-Z_$][\w$]*$/.test(name) ? name : JSON.stringify(name);
    return `    ${safe}: ${schemaToTS(schema, '    ')};`;
  });

const content = `/** 自动生成文件：由 scripts/gen-api.mjs 从 OpenAPI 3.1 规范生成，请勿手改。 */
export interface components {
  schemas: {
${blocks.join('\n')}
  };
}
`;
writeFileSync(outFile, content, 'utf8');
console.log(`Generated ${Object.keys(schemas).length} schemas -> ${outFile}`);

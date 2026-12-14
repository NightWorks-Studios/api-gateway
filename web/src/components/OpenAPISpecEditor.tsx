import { useEffect, useState } from 'react';
import { Code2, FileJson, Plus, Sparkles, Trash2, Wand2 } from 'lucide-react';
import { Button, Input, Label } from './ui/primitives';

type ParamIn = 'query' | 'path' | 'header';
type SchemaType = 'string' | 'integer' | 'number' | 'boolean' | 'object' | 'array';

interface FormParam {
  name: string;
  in: ParamIn;
  type: SchemaType;
  required: boolean;
  defaultVal: string;
  example: string;
  enumCsv: string;
  minVal: string;
  maxVal: string;
  description: string;
}

interface BodyField {
  name: string;
  type: SchemaType;
  required: boolean;
  defaultVal: string;
  example: string;
  enumCsv: string;
  minVal: string;
  maxVal: string;
  description: string;
}

interface OpenAPISpecEditorProps {
  value: Record<string, unknown> | undefined;
  onChange: (next: Record<string, unknown> | undefined) => void;
  routePath: string;
}

function asObj(v: unknown): Record<string, unknown> | null {
  if (typeof v !== 'object') return null;
  if (v === null) return null;
  if (Array.isArray(v)) return null;
  return v as Record<string, unknown>;
}

function asStr(v: unknown): string {
  if (v === undefined) return '';
  if (v === null) return '';
  if (typeof v === 'string') return v;
  try {
    return JSON.stringify(v);
  } catch {
    return String(v);
  }
}

function parseTypedLiteral(raw: string, schemaType: SchemaType): unknown {
  const s = raw.trim();
  if (!s) return undefined;
  if (schemaType === 'integer') {
    const n = parseInt(s, 10);
    return Number.isNaN(n) ? s : n;
  }
  if (schemaType === 'number') {
    const n = Number(s);
    return Number.isNaN(n) ? s : n;
  }
  if (schemaType === 'boolean') {
    if (s.toLowerCase() === 'true') return true;
    if (s.toLowerCase() === 'false') return false;
    return s;
  }
  if (schemaType === 'object' || schemaType === 'array') {
    try {
      return JSON.parse(s);
    } catch {
      return s;
    }
  }
  return s;
}

function inferSchemaType(val: unknown): SchemaType {
  if (typeof val === 'boolean') return 'boolean';
  if (typeof val === 'number') {
    return Number.isInteger(val) ? 'integer' : 'number';
  }
  if (Array.isArray(val)) return 'array';
  if (typeof val === 'object') {
    if (val !== null) return 'object';
  }
  return 'string';
}

function readMinMax(schema: Record<string, unknown>, st: SchemaType): { minVal: string; maxVal: string } {
  if (st === 'integer' || st === 'number') {
    return { minVal: asStr(schema.minimum), maxVal: asStr(schema.maximum) };
  }
  if (st === 'array') {
    return { minVal: asStr(schema.minItems), maxVal: asStr(schema.maxItems) };
  }
  if (st === 'string') {
    return { minVal: asStr(schema.minLength), maxVal: asStr(schema.maxLength) };
  }
  return { minVal: '', maxVal: '' };
}

function applyMinMax(target: Record<string, unknown>, st: SchemaType, minVal: string, maxVal: string) {
  const minNum = minVal.trim() !== '' ? Number(minVal.trim()) : NaN;
  const maxNum = maxVal.trim() !== '' ? Number(maxVal.trim()) : NaN;
  if (st === 'integer' || st === 'number') {
    if (!Number.isNaN(minNum)) target.minimum = minNum;
    if (!Number.isNaN(maxNum)) target.maximum = maxNum;
  } else if (st === 'array') {
    if (!Number.isNaN(minNum)) target.minItems = Math.trunc(minNum);
    if (!Number.isNaN(maxNum)) target.maxItems = Math.trunc(maxNum);
  } else if (st === 'string') {
    if (!Number.isNaN(minNum)) target.minLength = Math.trunc(minNum);
    if (!Number.isNaN(maxNum)) target.maxLength = Math.trunc(maxNum);
  }
}

function extractFormState(spec: Record<string, unknown> | undefined): {
  params: FormParam[];
  bodyFields: BodyField[];
  bodyRequired: boolean;
  responseExample: string;
  notes: string;
} {
  const params: FormParam[] = [];
  const bodyFields: BodyField[] = [];
  let bodyRequired = false;
  let responseExample = '';
  let notes = '';

  if (!spec) {
    return { params, bodyFields, bodyRequired, responseExample, notes };
  }

  if (Array.isArray(spec.parameters)) {
    for (const item of spec.parameters) {
      const p = asObj(item);
      if (!p) continue;
      const loc = p.in === 'path' || p.in === 'header' ? p.in : 'query';
      const schema = asObj(p.schema) || {};
      const st = (typeof schema.type === 'string' ? schema.type : 'string') as SchemaType;
      const enumList = Array.isArray(schema.enum) ? schema.enum.map(String).join(', ') : '';
      const mm = readMinMax(schema, st);
      params.push({
        name: typeof p.name === 'string' ? p.name : '',
        in: loc,
        type: st,
        required: Boolean(p.required) || loc === 'path',
        defaultVal: asStr(schema.default),
        example: asStr(p.example !== undefined ? p.example : schema.example),
        enumCsv: enumList,
        minVal: mm.minVal,
        maxVal: mm.maxVal,
        description: typeof p.description === 'string' ? p.description : '',
      });
    }
  }

  const reqBody = asObj(spec.requestBody);
  if (reqBody) {
    bodyRequired = Boolean(reqBody.required);
    const content = asObj(reqBody.content);
    const jsonMedia = content ? (asObj(content['application/json']) || asObj(Object.values(content)[0])) : null;
    const schema = jsonMedia ? asObj(jsonMedia.schema) : null;
    if (schema) {
      const reqSet = new Set<string>(
        Array.isArray(schema.required) ? schema.required.map(String) : [],
      );
      const props = asObj(schema.properties);
      if (props) {
        for (const [k, rawProp] of Object.entries(props)) {
          const prop = asObj(rawProp) || {};
          const st = (typeof prop.type === 'string' ? prop.type : 'string') as SchemaType;
          const enumList = Array.isArray(prop.enum) ? prop.enum.map(String).join(', ') : '';
          const mm = readMinMax(prop, st);
          bodyFields.push({
            name: k,
            type: st,
            required: reqSet.has(k),
            defaultVal: asStr(prop.default),
            example: asStr(prop.example),
            enumCsv: enumList,
            minVal: mm.minVal,
            maxVal: mm.maxVal,
            description: typeof prop.description === 'string' ? prop.description : '',
          });
        }
      }
    }
  }

  const responses = asObj(spec.responses);
  if (responses) {
    const ok = asObj(responses['200']) || asObj(responses['201']) || asObj(Object.values(responses)[0]);
    const content = ok ? asObj(ok.content) : null;
    const jsonMedia = content ? (asObj(content['application/json']) || asObj(Object.values(content)[0])) : null;
    if (jsonMedia) {
      if (jsonMedia.example !== undefined) {
        responseExample = typeof jsonMedia.example === 'string'
          ? jsonMedia.example
          : JSON.stringify(jsonMedia.example, null, 2);
      }
    }
  }

  if (typeof spec['x-notes'] === 'string') {
    notes = spec['x-notes'];
  }

  return { params, bodyFields, bodyRequired, responseExample, notes };
}

function buildSpecFromForm(
  baseSpec: Record<string, unknown> | undefined,
  params: FormParam[],
  bodyFields: BodyField[],
  bodyRequired: boolean,
  responseExample: string,
  notes: string,
): Record<string, unknown> | undefined {
  const next: Record<string, unknown> = baseSpec ? { ...baseSpec } : {};

  const validParams = params.filter((p) => p.name.trim().length > 0);
  if (validParams.length > 0) {
    next.parameters = validParams.map((p) => {
      const schema: Record<string, unknown> = { type: p.type };
      const def = parseTypedLiteral(p.defaultVal, p.type);
      if (def !== undefined) schema.default = def;
      if (p.enumCsv.trim()) {
        schema.enum = p.enumCsv.split(',').map((s) => parseTypedLiteral(s, p.type)).filter((v) => v !== undefined);
      }
      applyMinMax(schema, p.type, p.minVal, p.maxVal);
      const ex = parseTypedLiteral(p.example, p.type);
      const out: Record<string, unknown> = {
        name: p.name.trim(),
        in: p.in,
        required: p.in === 'path' ? true : p.required,
        schema,
      };
      if (p.description.trim()) out.description = p.description.trim();
      if (ex !== undefined) out.example = ex;
      return out;
    });
  } else {
    delete next.parameters;
  }

  const validBody = bodyFields.filter((f) => f.name.trim().length > 0);
  if (validBody.length > 0) {
    const properties: Record<string, unknown> = {};
    const required: string[] = [];
    const exampleObj: Record<string, unknown> = {};

    for (const f of validBody) {
      const key = f.name.trim();
      const prop: Record<string, unknown> = { type: f.type };
      if (f.description.trim()) prop.description = f.description.trim();
      const def = parseTypedLiteral(f.defaultVal, f.type);
      if (def !== undefined) prop.default = def;
      const ex = parseTypedLiteral(f.example, f.type);
      if (ex !== undefined) prop.example = ex;
      if (f.enumCsv.trim()) {
        prop.enum = f.enumCsv.split(',').map((s) => parseTypedLiteral(s, f.type)).filter((v) => v !== undefined);
      }
      applyMinMax(prop, f.type, f.minVal, f.maxVal);
      properties[key] = prop;
      if (f.required) required.push(key);
      if (ex !== undefined) {
        exampleObj[key] = ex;
      } else if (def !== undefined) {
        exampleObj[key] = def;
      }
    }

    const bodySchema: Record<string, unknown> = {
      type: 'object',
      properties,
    };
    if (required.length > 0) bodySchema.required = required;

    const jsonMedia: Record<string, unknown> = { schema: bodySchema };
    if (Object.keys(exampleObj).length > 0) {
      jsonMedia.example = exampleObj;
    }

    next.requestBody = {
      required: bodyRequired || required.length > 0,
      content: {
        'application/json': jsonMedia,
      },
    };
  } else {
    delete next.requestBody;
  }

  if (responseExample.trim()) {
    let parsed: unknown = responseExample.trim();
    try {
      parsed = JSON.parse(responseExample);
    } catch {
      // keep raw string if not valid JSON yet
    }
    const existingResponses = asObj(next.responses) ? { ...(next.responses as Record<string, unknown>) } : {};
    existingResponses['200'] = {
      description: '成功响应',
      content: {
        'application/json': {
          example: parsed,
        },
      },
    };
    next.responses = existingResponses;
  } else if (asObj(next.responses)) {
    const copy = { ...(next.responses as Record<string, unknown>) };
    delete copy['200'];
    if (Object.keys(copy).length === 0) {
      delete next.responses;
    } else {
      next.responses = copy;
    }
  }

  if (notes.trim()) {
    next['x-notes'] = notes.trim();
  } else {
    delete next['x-notes'];
  }

  return Object.keys(next).length > 0 ? next : undefined;
}

export function OpenAPISpecEditor({ value, onChange, routePath }: OpenAPISpecEditorProps) {
  const [mode, setMode] = useState<'visual' | 'json'>('visual');
  const [params, setParams] = useState<FormParam[]>([]);
  const [bodyFields, setBodyFields] = useState<BodyField[]>([]);
  const [bodyRequired, setBodyRequired] = useState(false);
  const [responseExample, setResponseExample] = useState('');
  const [notes, setNotes] = useState('');

  const [rawJson, setRawJson] = useState('');
  const [jsonError, setJsonError] = useState<string | null>(null);

  const [showImportBody, setShowImportBody] = useState(false);
  const [sampleBodyText, setSampleBodyText] = useState('');
  const [sampleBodyErr, setSampleBodyErr] = useState<string | null>(null);

  // Sync incoming value when switching routes or opening modal
  useEffect(() => {
    const state = extractFormState(value);
    setParams(state.params);
    setBodyFields(state.bodyFields);
    setBodyRequired(state.bodyRequired);
    setResponseExample(state.responseExample);
    setNotes(state.notes);
    setRawJson(value ? JSON.stringify(value, null, 2) : '');
    setJsonError(null);
  }, [value === undefined ? 'empty' : 'populated']);

  const emitVisual = (
    nextParams: FormParam[],
    nextBody: BodyField[],
    nextBodyReq: boolean,
    nextResp: string,
    nextNotes: string,
  ) => {
    const built = buildSpecFromForm(value, nextParams, nextBody, nextBodyReq, nextResp, nextNotes);
    setRawJson(built ? JSON.stringify(built, null, 2) : '');
    setJsonError(null);
    onChange(built);
  };

  const handleExtractPathParams = () => {
    const matches = routePath.matchAll(/[:*]([a-zA-Z_][a-zA-Z0-9_]*)/g);
    const existingNames = new Set(params.filter((p) => p.in === 'path').map((p) => p.name));
    const added: FormParam[] = [];
    for (const m of matches) {
      const name = m[1];
      if (!existingNames.has(name)) {
        existingNames.add(name);
        added.push({
          name,
          in: 'path',
          type: 'string',
          required: true,
          defaultVal: '',
          example: '',
          enumCsv: '',
          minVal: '',
          maxVal: '',
          description: '',
        });
      }
    }
    if (added.length > 0) {
      const next = [...params, ...added];
      setParams(next);
      emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
    }
  };

  const handleImportSampleBody = () => {
    setSampleBodyErr(null);
    try {
      const parsed = JSON.parse(sampleBodyText);
      const obj = asObj(parsed);
      if (!obj) {
        setSampleBodyErr('请输入顶层为 JSON 对象 {...} 的示例数据');
        return;
      }
      const existing = new Map(bodyFields.map((f) => [f.name, f]));
      for (const [k, v] of Object.entries(obj)) {
        const st = inferSchemaType(v);
        const prev = existing.get(k);
        existing.set(k, {
          name: k,
          type: st,
          required: prev ? prev.required : false,
          defaultVal: prev ? prev.defaultVal : '',
          example: asStr(v),
          enumCsv: prev ? prev.enumCsv : '',
          minVal: prev ? prev.minVal : '',
          maxVal: prev ? prev.maxVal : '',
          description: prev ? prev.description : '',
        });
      }
      const nextBody = Array.from(existing.values());
      setBodyFields(nextBody);
      emitVisual(params, nextBody, bodyRequired, responseExample, notes);
      setShowImportBody(false);
      setSampleBodyText('');
    } catch (e) {
      setSampleBodyErr(e instanceof Error ? e.message : 'JSON 格式无效');
    }
  };

  const handleRawJsonChange = (text: string) => {
    setRawJson(text);
    const trimmed = text.trim();
    if (!trimmed) {
      setJsonError(null);
      onChange(undefined);
      setParams([]);
      setBodyFields([]);
      setBodyRequired(false);
      setResponseExample('');
      setNotes('');
      return;
    }
    try {
      let parsed = JSON.parse(trimmed);
      let obj = asObj(parsed);
      if (!obj) {
        setJsonError('根节点必须是 JSON 对象（OpenAPI 3.0 Operation Object）');
        return;
      }
      // If user pasted a full OpenAPI 3.0 document with `paths`, extract the first operation
      const paths = asObj(obj.paths);
      if (paths) {
        const firstPath = asObj(Object.values(paths)[0]);
        if (firstPath) {
          const opKeys = ['post', 'get', 'put', 'patch', 'delete'];
          for (const k of opKeys) {
            const op = asObj(firstPath[k]);
            if (op) {
              obj = op;
              setRawJson(JSON.stringify(op, null, 2));
              break;
            }
          }
        }
      }
      setJsonError(null);
      onChange(obj);
      const state = extractFormState(obj);
      setParams(state.params);
      setBodyFields(state.bodyFields);
      setBodyRequired(state.bodyRequired);
      setResponseExample(state.responseExample);
      setNotes(state.notes);
    } catch (e) {
      setJsonError(e instanceof Error ? e.message : 'JSON 解析失败');
    }
  };

  const handleFormatJson = () => {
    if (!rawJson.trim()) return;
    try {
      const parsed = JSON.parse(rawJson);
      setRawJson(JSON.stringify(parsed, null, 2));
      setJsonError(null);
    } catch (e) {
      setJsonError(e instanceof Error ? e.message : 'JSON 解析失败');
    }
  };

  const handleClear = () => {
    setParams([]);
    setBodyFields([]);
    setBodyRequired(false);
    setResponseExample('');
    setNotes('');
    setRawJson('');
    setJsonError(null);
    onChange(undefined);
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2 pb-2 border-b border-border">
        <div className="inline-flex rounded-md border border-border bg-muted/40 p-0.5">
          <button
            type="button"
            onClick={() => setMode('visual')}
            className={
              'inline-flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium rounded-sm transition-colors ' +
              (mode === 'visual' ? 'bg-background text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground')
            }
          >
            <Sparkles className="w-3.5 h-3.5" />
            可视化表单
          </button>
          <button
            type="button"
            onClick={() => {
              if (value) setRawJson(JSON.stringify(value, null, 2));
              setMode('json');
            }}
            className={
              'inline-flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium rounded-sm transition-colors ' +
              (mode === 'json' ? 'bg-background text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground')
            }
          >
            <Code2 className="w-3.5 h-3.5" />
            OpenAPI JSON 源码
          </button>
        </div>

        <div className="flex items-center gap-2">
          <span className="text-[11px] text-muted-foreground">
            OpenAPI 3.0.3 Operation · 同步至公开文档
          </span>
          {value ? (
            <Button type="button" variant="ghost" size="sm" className="h-7 text-xs text-muted-foreground" onClick={handleClear}>
              清空
            </Button>
          ) : null}
        </div>
      </div>

      {mode === 'visual' ? (
        <div className="space-y-5">
          {/* Path / Query / Header Parameters */}
          <div className="space-y-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <Label className="text-xs font-semibold">请求参数（Path / Query / Header）</Label>
                <p className="text-[11px] text-muted-foreground">定义 URL 路径参数、查询参数或自定义请求头</p>
              </div>
              <div className="flex items-center gap-1.5">
                {routePath.includes(':') || routePath.includes('*') ? (
                  <Button type="button" variant="outline" size="sm" className="h-7 text-xs" onClick={handleExtractPathParams}>
                    <Wand2 className="w-3 h-3 mr-1" />
                    提取路径参数
                  </Button>
                ) : null}
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-7 text-xs"
                  onClick={() => {
                    const next = [
                      ...params,
                      {
                        name: '',
                        in: 'query' as ParamIn,
                        type: 'string' as SchemaType,
                        required: false,
                        defaultVal: '',
                        example: '',
                        enumCsv: '',
                        minVal: '',
                        maxVal: '',
                        description: '',
                      },
                    ];
                    setParams(next);
                  }}
                >
                  <Plus className="w-3 h-3 mr-1" />
                  添加参数
                </Button>
              </div>
            </div>

            {params.length === 0 ? (
              <div className="rounded-md border border-dashed border-border py-4 text-center text-xs text-muted-foreground">
                暂无 Path / Query / Header 参数
              </div>
            ) : (
              <div className="space-y-2">
                {params.map((p, idx) => (
                  <div key={idx} className="rounded-md border border-border bg-muted/20 p-2.5 space-y-2">
                    <div className="grid grid-cols-12 gap-2 items-center">
                      <Input
                        className="col-span-3 h-8 text-xs font-mono"
                        placeholder="参数名"
                        value={p.name}
                        onChange={(e) => {
                          const next = params.map((item, i) => (i === idx ? { ...item, name: e.target.value } : item));
                          setParams(next);
                          emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                        }}
                      />
                      <select
                        className="col-span-2 h-8 rounded-md border border-input bg-background px-2 text-xs"
                        value={p.in}
                        onChange={(e) => {
                          const loc = e.target.value as ParamIn;
                          const next = params.map((item, i) =>
                            i === idx ? { ...item, in: loc, required: loc === 'path' ? true : item.required } : item,
                          );
                          setParams(next);
                          emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                        }}
                      >
                        <option value="query">Query</option>
                        <option value="path">Path</option>
                        <option value="header">Header</option>
                      </select>
                      <select
                        className="col-span-2 h-8 rounded-md border border-input bg-background px-2 text-xs"
                        value={p.type}
                        onChange={(e) => {
                          const next = params.map((item, i) => (i === idx ? { ...item, type: e.target.value as SchemaType } : item));
                          setParams(next);
                          emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                        }}
                      >
                        <option value="string">string</option>
                        <option value="integer">integer</option>
                        <option value="number">number</option>
                        <option value="boolean">boolean</option>
                      </select>
                      <label className="col-span-2 flex items-center gap-1.5 text-xs text-muted-foreground cursor-pointer">
                        <input
                          type="checkbox"
                          checked={p.in === 'path' ? true : p.required}
                          disabled={p.in === 'path'}
                          onChange={(e) => {
                            const next = params.map((item, i) => (i === idx ? { ...item, required: e.target.checked } : item));
                            setParams(next);
                            emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                          }}
                        />
                        必填
                      </label>
                      <Input
                        className="col-span-2 h-8 text-xs font-mono"
                        placeholder="示例值"
                        value={p.example}
                        onChange={(e) => {
                          const next = params.map((item, i) => (i === idx ? { ...item, example: e.target.value } : item));
                          setParams(next);
                          emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                        }}
                      />
                      <div className="col-span-1 flex justify-end">
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          className="h-7 w-7 text-muted-foreground hover:text-destructive"
                          onClick={() => {
                            const next = params.filter((_, i) => i !== idx);
                            setParams(next);
                            emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                          }}
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </Button>
                      </div>
                    </div>
                    <div className="grid grid-cols-12 gap-2">
                      <Input
                        className="col-span-2 h-7 text-xs font-mono"
                        placeholder="默认值"
                        value={p.defaultVal}
                        onChange={(e) => {
                          const next = params.map((item, i) => (i === idx ? { ...item, defaultVal: e.target.value } : item));
                          setParams(next);
                          emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                        }}
                      />
                      <Input
                        className="col-span-2 h-7 text-xs font-mono"
                        placeholder="枚举,逗号隔"
                        value={p.enumCsv}
                        onChange={(e) => {
                          const next = params.map((item, i) => (i === idx ? { ...item, enumCsv: e.target.value } : item));
                          setParams(next);
                          emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                        }}
                      />
                      <Input
                        className="col-span-2 h-7 text-xs font-mono"
                        placeholder="最小/最短"
                        value={p.minVal}
                        onChange={(e) => {
                          const next = params.map((item, i) => (i === idx ? { ...item, minVal: e.target.value } : item));
                          setParams(next);
                          emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                        }}
                      />
                      <Input
                        className="col-span-2 h-7 text-xs font-mono"
                        placeholder="最大/最长"
                        value={p.maxVal}
                        onChange={(e) => {
                          const next = params.map((item, i) => (i === idx ? { ...item, maxVal: e.target.value } : item));
                          setParams(next);
                          emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                        }}
                      />
                      <Input
                        className="col-span-4 h-7 text-xs"
                        placeholder="参数说明（显示在用户文档中）"
                        value={p.description}
                        onChange={(e) => {
                          const next = params.map((item, i) => (i === idx ? { ...item, description: e.target.value } : item));
                          setParams(next);
                          emitVisual(next, bodyFields, bodyRequired, responseExample, notes);
                        }}
                      />
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Request Body JSON Fields */}
          <div className="space-y-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <Label className="text-xs font-semibold">请求体字段（JSON Body）</Label>
                <p className="text-[11px] text-muted-foreground">对应 application/json 请求体；复杂嵌套结构或 oneOf 可切到 JSON 源码编辑</p>
              </div>
              <div className="flex items-center gap-1.5">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-7 text-xs"
                  onClick={() => setShowImportBody(!showImportBody)}
                >
                  <FileJson className="w-3 h-3 mr-1" />
                  从示例 JSON 导入
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-7 text-xs"
                  onClick={() => {
                    const next = [
                      ...bodyFields,
                      {
                        name: '',
                        type: 'string' as SchemaType,
                        required: false,
                        defaultVal: '',
                        example: '',
                        enumCsv: '',
                        minVal: '',
                        maxVal: '',
                        description: '',
                      },
                    ];
                    setBodyFields(next);
                  }}
                >
                  <Plus className="w-3 h-3 mr-1" />
                  添加字段
                </Button>
              </div>
            </div>

            {showImportBody ? (
              <div className="rounded-md border border-border bg-muted/30 p-3 space-y-2">
                <Label className="text-xs">粘贴请求体 JSON 示例，自动推断字段名与类型</Label>
                <textarea
                  className="w-full h-24 rounded-md border border-input bg-background p-2 font-mono text-xs focus:outline-none focus:ring-1 focus:ring-ring"
                  placeholder='{"version": "v7", "count": 1}'
                  value={sampleBodyText}
                  onChange={(e) => setSampleBodyText(e.target.value)}
                />
                {sampleBodyErr ? <p className="text-xs text-destructive">{sampleBodyErr}</p> : null}
                <div className="flex justify-end gap-2">
                  <Button type="button" variant="ghost" size="sm" className="h-7 text-xs" onClick={() => setShowImportBody(false)}>
                    取消
                  </Button>
                  <Button type="button" size="sm" className="h-7 text-xs" onClick={handleImportSampleBody}>
                    导入字段
                  </Button>
                </div>
              </div>
            ) : null}

            {bodyFields.length === 0 ? (
              <div className="rounded-md border border-dashed border-border py-4 text-center text-xs text-muted-foreground">
                暂无 JSON Body 字段
              </div>
            ) : (
              <div className="space-y-2">
                {bodyFields.map((f, idx) => (
                  <div key={idx} className="rounded-md border border-border bg-muted/20 p-2.5 space-y-2">
                    <div className="grid grid-cols-12 gap-2 items-center">
                      <Input
                        className="col-span-3 h-8 text-xs font-mono"
                        placeholder="字段名"
                        value={f.name}
                        onChange={(e) => {
                          const next = bodyFields.map((item, i) => (i === idx ? { ...item, name: e.target.value } : item));
                          setBodyFields(next);
                          emitVisual(params, next, bodyRequired, responseExample, notes);
                        }}
                      />
                      <select
                        className="col-span-3 h-8 rounded-md border border-input bg-background px-2 text-xs"
                        value={f.type}
                        onChange={(e) => {
                          const next = bodyFields.map((item, i) => (i === idx ? { ...item, type: e.target.value as SchemaType } : item));
                          setBodyFields(next);
                          emitVisual(params, next, bodyRequired, responseExample, notes);
                        }}
                      >
                        <option value="string">string</option>
                        <option value="integer">integer</option>
                        <option value="number">number</option>
                        <option value="boolean">boolean</option>
                        <option value="object">object</option>
                        <option value="array">array</option>
                      </select>
                      <label className="col-span-2 flex items-center gap-1.5 text-xs text-muted-foreground cursor-pointer">
                        <input
                          type="checkbox"
                          checked={f.required}
                          onChange={(e) => {
                            const next = bodyFields.map((item, i) => (i === idx ? { ...item, required: e.target.checked } : item));
                            setBodyFields(next);
                            emitVisual(params, next, bodyRequired, responseExample, notes);
                          }}
                        />
                        必填
                      </label>
                      <Input
                        className="col-span-3 h-8 text-xs font-mono"
                        placeholder="示例值"
                        value={f.example}
                        onChange={(e) => {
                          const next = bodyFields.map((item, i) => (i === idx ? { ...item, example: e.target.value } : item));
                          setBodyFields(next);
                          emitVisual(params, next, bodyRequired, responseExample, notes);
                        }}
                      />
                      <div className="col-span-1 flex justify-end">
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          className="h-7 w-7 text-muted-foreground hover:text-destructive"
                          onClick={() => {
                            const next = bodyFields.filter((_, i) => i !== idx);
                            setBodyFields(next);
                            emitVisual(params, next, bodyRequired, responseExample, notes);
                          }}
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </Button>
                      </div>
                    </div>
                    <div className="grid grid-cols-12 gap-2">
                      <Input
                        className="col-span-2 h-7 text-xs font-mono"
                        placeholder="默认值"
                        value={f.defaultVal}
                        onChange={(e) => {
                          const next = bodyFields.map((item, i) => (i === idx ? { ...item, defaultVal: e.target.value } : item));
                          setBodyFields(next);
                          emitVisual(params, next, bodyRequired, responseExample, notes);
                        }}
                      />
                      <Input
                        className="col-span-2 h-7 text-xs font-mono"
                        placeholder="枚举,逗号隔"
                        value={f.enumCsv}
                        onChange={(e) => {
                          const next = bodyFields.map((item, i) => (i === idx ? { ...item, enumCsv: e.target.value } : item));
                          setBodyFields(next);
                          emitVisual(params, next, bodyRequired, responseExample, notes);
                        }}
                      />
                      <Input
                        className="col-span-2 h-7 text-xs font-mono"
                        placeholder="最小/最少"
                        value={f.minVal}
                        onChange={(e) => {
                          const next = bodyFields.map((item, i) => (i === idx ? { ...item, minVal: e.target.value } : item));
                          setBodyFields(next);
                          emitVisual(params, next, bodyRequired, responseExample, notes);
                        }}
                      />
                      <Input
                        className="col-span-2 h-7 text-xs font-mono"
                        placeholder="最大/最多"
                        value={f.maxVal}
                        onChange={(e) => {
                          const next = bodyFields.map((item, i) => (i === idx ? { ...item, maxVal: e.target.value } : item));
                          setBodyFields(next);
                          emitVisual(params, next, bodyRequired, responseExample, notes);
                        }}
                      />
                      <Input
                        className="col-span-4 h-7 text-xs"
                        placeholder="字段说明（显示在用户文档中）"
                        value={f.description}
                        onChange={(e) => {
                          const next = bodyFields.map((item, i) => (i === idx ? { ...item, description: e.target.value } : item));
                          setBodyFields(next);
                          emitVisual(params, next, bodyRequired, responseExample, notes);
                        }}
                      />
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Response 200 Example */}
          <div className="space-y-1.5">
            <Label className="text-xs font-semibold">成功响应示例（200 OK JSON，可选）</Label>
            <textarea
              className="w-full h-24 rounded-md border border-input bg-background p-2 font-mono text-xs focus:outline-none focus:ring-1 focus:ring-ring"
              placeholder='{"code": 200, "data": {...}}'
              value={responseExample}
              onChange={(e) => {
                setResponseExample(e.target.value);
                emitVisual(params, bodyFields, bodyRequired, e.target.value, notes);
              }}
            />
          </div>

          {/* x-notes */}
          <div className="space-y-1.5">
            <Label className="text-xs font-semibold">调用注意事项（x-notes，可选）</Label>
            <textarea
              className="w-full h-16 rounded-md border border-input bg-background p-2 text-xs focus:outline-none focus:ring-1 focus:ring-ring"
              placeholder="例如：支持传入 IANA 时区名称，默认返回 UTC；单次最多生成 100 个 UUID。"
              value={notes}
              onChange={(e) => {
                setNotes(e.target.value);
                emitVisual(params, bodyFields, bodyRequired, responseExample, e.target.value);
              }}
            />
          </div>
        </div>
      ) : (
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <p className="text-xs text-muted-foreground">
              直接粘贴标准 OpenAPI 3.0 Operation Object（或完整 OpenAPI 文档自动提取首个 Operation）
            </p>
            <Button type="button" variant="outline" size="sm" className="h-7 text-xs" onClick={handleFormatJson}>
              格式化 JSON
            </Button>
          </div>
          <textarea
            className="w-full h-72 rounded-md border border-input bg-background p-3 font-mono text-xs leading-relaxed focus:outline-none focus:ring-1 focus:ring-ring"
            placeholder={'{\n  "parameters": [],\n  "requestBody": {\n    "required": true,\n    "content": {\n      "application/json": {\n        "schema": { "type": "object", "properties": {} }\n      }\n    }\n  }\n}'}
            value={rawJson}
            onChange={(e) => handleRawJsonChange(e.target.value)}
          />
          {jsonError ? (
            <p className="text-xs text-destructive">JSON 校验失败：{jsonError}</p>
          ) : rawJson.trim() ? (
            <p className="text-xs text-emerald-600 dark:text-emerald-400">OpenAPI 3.0 JSON 格式有效</p>
          ) : null}
        </div>
      )}
    </div>
  );
}

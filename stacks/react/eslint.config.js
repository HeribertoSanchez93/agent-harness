// Plantilla de agent-harness para el stack React.
//
// JavaScript y JSX se analizan sin instalar nada más.
//
// TypeScript: los archivos .ts y .tsx se analizan con el parser de Babel, que
// lee la sintaxis de TypeScript sin depender de la versión del compilador.
// Instálalo en el proyecto:
//
//   pnpm add -D @babel/core @babel/eslint-parser
//
// Esos paquetes piden Node 22.18 o superior.
//
// Sin esos paquetes cada archivo TypeScript falla con "Parsing error".
// Instalar las dependencias es el arreglo: esta configuración no se edita.
let babelParser = null;
try {
  babelParser = (await import('@babel/eslint-parser')).default;
} catch (error) {
  // Un proyecto solo de JavaScript no lo tiene instalado, y no lo necesita.
  // Cualquier otro fallo se avisa: sin el parser, TypeScript no se analiza.
  const absent = /^Cannot find (package|module) '@babel\/eslint-parser'/.test(error?.message ?? '');
  if (!absent) {
    console.warn(`agent-harness: no se pudo cargar @babel/eslint-parser (${error?.message ?? error}); los archivos TypeScript no se analizan. Comprueba que @babel/core está instalado.`);
  }
}

// La sintaxis que Babel no activa por defecto y TypeScript sí admite.
const typescript = ['typescript', 'decorators-legacy', 'decoratorAutoAccessors', 'deferredImportEvaluation'];

const withBabel = (plugins) => ({
  parser: babelParser,
  parserOptions: {
    requireConfigFile: false,
    // La configuración de Babel del proyecto no interviene en el análisis.
    babelOptions: { babelrc: false, configFile: false, parserOpts: { plugins } },
  },
});

// Solo el código de producto: fuera de estas carpetas la plantilla no cambia
// qué archivos analiza ESLint.
const product = [
  'src/**/*.{ts,tsx,js,jsx,mjs,cjs}',
  'app/**/*.{ts,tsx,js,jsx,mjs,cjs}',
];

export default [
  {
    files: ['{src,app}/**/*.{js,jsx,mjs,cjs}'],
    languageOptions: {
      parserOptions: { ecmaFeatures: { jsx: true } },
    },
  },
  ...(babelParser
    ? [
        { files: ['{src,app}/**/*.ts'], languageOptions: withBabel(typescript) },
        { files: ['{src,app}/**/*.tsx'], languageOptions: withBabel([...typescript, 'jsx']) },
      ]
    : []),
  {
    files: product,
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [
            {
              name: 'react',
              importNames: ['useEffect', 'useLayoutEffect'],
              message:
                'useEffect está prohibido en código de producto. Calcula valores derivados en render, usa manejadores de eventos (onClick, etc.) o CSS/APIs declarativas.',
            },
          ],
        },
      ],
      'no-restricted-syntax': [
        'error',
        {
          selector:
            "CallExpression[callee.property.name=/^use(Layout)?Effect$/]",
          message:
            'React.useEffect / React.useLayoutEffect están prohibidos en código de producto.',
        },
      ],
    },
  },
];

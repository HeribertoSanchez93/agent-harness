// Plantilla de agent-harness para el stack React.
//
// TypeScript: los archivos .ts y .tsx se analizan con el parser de
// typescript-eslint. Instálalo en el proyecto:
//
//   pnpm add -D typescript-eslint
//
// Sin ese paquete solo se analiza JavaScript, y cada archivo TypeScript
// falla con "Parsing error". Instalar la dependencia es el arreglo: esta
// configuración no se edita. typescript-eslint admite un rango de versiones
// de TypeScript y avisa cuando la instalada queda fuera.
let tsParser = null;
try {
  tsParser = (await import('typescript-eslint')).parser;
} catch (error) {
  // Un proyecto solo de JavaScript no lo tiene instalado, y no lo necesita.
  // Cualquier otro fallo se avisa: sin el parser, TypeScript no se analiza.
  if (error?.code !== 'ERR_MODULE_NOT_FOUND') {
    console.warn(`agent-harness: no se pudo cargar typescript-eslint (${error?.message ?? error}); los archivos TypeScript no se analizan.`);
  }
}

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
  ...(tsParser
    ? [
        {
          files: ['{src,app}/**/*.{ts,tsx}'],
          languageOptions: {
            parser: tsParser,
            parserOptions: { ecmaFeatures: { jsx: true } },
          },
        },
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

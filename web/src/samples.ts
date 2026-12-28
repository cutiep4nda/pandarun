/** Input that the example programs read. */
export const sampleInput = "Panda\n";

/** Example programs by language ID. Other languages start empty. */
export const samples: Record<string, string> = {
  python: `name = input()
print(f"Hello, {name}!")
`,
  javascript: `const name = require("fs").readFileSync(0, "utf8").trim();
console.log(\`Hello, \${name}!\`);
`,
  c: `#include <stdio.h>

int main(void) {
    char name[64];
    if (scanf("%63s", name) == 1) {
        printf("Hello, %s!\\n", name);
    }
    return 0;
}
`,
  cpp: `#include <iostream>
#include <string>

int main() {
    std::string name;
    std::getline(std::cin, name);
    std::cout << "Hello, " << name << "!\\n";
}
`,
};

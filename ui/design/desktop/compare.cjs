#!/usr/bin/env node
// Already-sanitized PNGs only; no browser, npm, resizing, similarity threshold or parity verdict.
// node ui/design/desktop/compare.cjs [artifacts] [references] [--mapping mapping.json]
// Optional mapping is an array of {name,reference,prototype,reference_crop?,prototype_crop?,limitations?}.
// Entries override built-ins by name (or add a pair); missing/unreadable/mismatched inputs remain in comparison.json.
const fs = require('node:fs');
const path = require('node:path');
const zlib = require('node:zlib');
const crypto = require('node:crypto');
const assert = require('node:assert/strict');
const paeth = (a,b,c) => {const p=a+b-c,pa=Math.abs(p-a),pb=Math.abs(p-b),pc=Math.abs(p-c);return pa<=pb && pa<=pc ? a : pb<=pc ? b : c;};
function decode(file) {return decodeBuffer(fs.readFileSync(file));}
function decodeBuffer(png) {
  assert.equal(png.subarray(0,8).toString('hex'),'89504e470d0a1a0a','PNG signature');
  let width,height,channels,ended=false;
  const chunks=[];
  for(let offset=8;offset<png.length;) {
    assert(offset+12<=png.length,'complete PNG chunk header');
    const length=png.readUInt32BE(offset),type=png.toString('ascii',offset+4,offset+8);
    assert(offset+length+12<=png.length,'complete PNG chunk');
    const data=png.subarray(offset+8,offset+8+length);
    assert.equal(png.readUInt32BE(offset+8+length),crc32(png.subarray(offset+4,offset+8+length)),type+' CRC');
    if(type==='IHDR') {
      assert.equal(length,13,'IHDR size');width=data.readUInt32BE(0);height=data.readUInt32BE(4);
      assert(width>0 && height>0 && width*height<=50000000,'bounded PNG dimensions');
      assert.equal(data[8],8,'8-bit PNG');assert([2,6].includes(data[9]),'RGB or RGBA PNG');channels=data[9]===2 ? 3 : 4;
      assert.equal(data[10],0,'PNG compression');assert.equal(data[11],0,'PNG filter method');assert.equal(data[12],0,'non-interlaced PNG');
    }
    if(type==='IDAT') chunks.push(data);
    if(type==='IEND') {ended=true;break;}
    offset+=length+12;
  }
  assert(width && height && channels && ended && chunks.length,'complete supported PNG');
  const stride=width*channels,raw=zlib.inflateSync(Buffer.concat(chunks),{maxOutputLength:(stride+1)*height});
  assert.equal(raw.length,(stride+1)*height,'decoded scanline length');
  const pixels=Buffer.alloc(width*height*3);
  let previous=Buffer.alloc(stride);
  for(let y=0;y<height;y++) {
    const filter=raw[y*(stride+1)],row=Buffer.from(raw.subarray(y*(stride+1)+1,(y+1)*(stride+1)));
    assert(filter<=4,'PNG filter');
    for(let i=0;i<stride;i++) {
      const a=i>=channels ? row[i-channels] : 0,b=previous[i],c=i>=channels ? previous[i-channels] : 0;
      row[i]=(row[i]+(filter===0 ? 0 : filter===1 ? a : filter===2 ? b : filter===3 ? Math.floor((a+b)/2) : paeth(a,b,c)))&255;
    }
    for(let x=0;x<width;x++) for(let c=0;c<3;c++) {
      // Compare visible RGB on a white canvas, not hidden RGB underneath transparent pixels.
      const alpha=channels===4 ? row[x*channels+3]/255 : 1;
      pixels[(y*width+x)*3+c]=Math.round(row[x*channels+c]*alpha+255*(1-alpha));
    }
    previous=row;
  }
  return {width,height,pixels};
}
function crc32(data) {
  let crc=0xffffffff;
  for(const byte of data) {crc^=byte;for(let n=0;n<8;n++) crc=(crc>>>1)^(crc&1 ? 0xedb88320 : 0);}
  return (crc^0xffffffff)>>>0;
}
function chunk(type,data) {
  const name=Buffer.from(type),length=Buffer.alloc(4),crc=Buffer.alloc(4);
  length.writeUInt32BE(data.length);crc.writeUInt32BE(crc32(Buffer.concat([name,data])));
  return Buffer.concat([length,name,data,crc]);
}
function encode(image) {
  const header=Buffer.alloc(13);header.writeUInt32BE(image.width);header.writeUInt32BE(image.height,4);header[8]=8;header[9]=2;
  const rows=[];for(let y=0;y<image.height;y++) rows.push(Buffer.from([0]),image.pixels.subarray(y*image.width*3,(y+1)*image.width*3));
  return Buffer.concat([Buffer.from('89504e470d0a1a0a','hex'),chunk('IHDR',header),chunk('IDAT',zlib.deflateSync(Buffer.concat(rows))),chunk('IEND',Buffer.alloc(0))]);
}
function crop(image,region) {
  if(!region) return image;
  const {x,y,width,height}=region;
  assert([x,y,width,height].every(Number.isInteger) && x>=0 && y>=0 && width>0 && height>0 && x+width<=image.width && y+height<=image.height,'crop must be integer pixels entirely inside image');
  const pixels=Buffer.alloc(width*height*3);
  for(let row=0;row<height;row++) image.pixels.copy(pixels,row*width*3,((y+row)*image.width+x)*3,((y+row)*image.width+x+width)*3);
  return {width,height,pixels};
}
function sideBySide(left,right) {
  const width=left.width+right.width+8,height=Math.max(left.height,right.height),pixels=Buffer.alloc(width*height*3,220);
  for(const [image,start] of [[left,0],[right,left.width+8]]) for(let y=0;y<image.height;y++) image.pixels.copy(pixels,(y*width+start)*3,y*image.width*3,(y+1)*image.width*3);
  return {width,height,pixels};
}
function differences(left,right) {
  assert.equal(left.width,right.width,'difference needs equal width');assert.equal(left.height,right.height,'difference needs equal height');
  const pixels=Buffer.alloc(left.pixels.length);
  let error=0,changed=0,maximum=0;
  for(let p=0;p<left.width*left.height;p++) {
    let different=false;
    for(let c=0;c<3;c++) {
      const index=p*3+c,delta=Math.abs(left.pixels[index]-right.pixels[index]);
      // Darker pixels show larger differences; factor 4 is visualization gain, not a pass threshold.
      pixels[index]=255-Math.min(255,delta*4);error+=delta;maximum=Math.max(maximum,delta);different ||= delta!==0;
    }
    if(different) changed++;
  }
  return {image:{width:left.width,height:left.height,pixels},metrics:{mean_absolute_rgb_error:Number((error/left.pixels.length).toFixed(4)),different_pixels:changed,total_pixels:left.width*left.height,maximum_channel_delta:maximum}};
}
function selfTest() {
  const source={width:2,height:2,pixels:Buffer.from([0,20,40,60,80,100,120,140,160,180,200,220])};
  assert.deepEqual(decodeBuffer(encode(source)),source,'PNG encoder/decoder round-trip');
  const rgbaHeader=Buffer.alloc(13);rgbaHeader.writeUInt32BE(1);rgbaHeader.writeUInt32BE(1,4);rgbaHeader[8]=8;rgbaHeader[9]=6;
  const rgba=Buffer.concat([Buffer.from('89504e470d0a1a0a','hex'),chunk('IHDR',rgbaHeader),chunk('IDAT',zlib.deflateSync(Buffer.from([0,255,0,0,0]))),chunk('IEND',Buffer.alloc(0))]);
  assert.deepEqual(decodeBuffer(rgba).pixels,Buffer.from([255,255,255]),'transparent RGBA composites on white');
  assert.deepEqual(crop(source,{x:1,y:0,width:1,height:2}).pixels,Buffer.from([60,80,100,180,200,220]),'crop chooses exact pixels');
  assert.throws(()=>crop(source,{x:1,y:0,width:2,height:2}),/entirely inside/,'out-of-bounds crops fail instead of padding');
  assert.equal(differences(source,source).metrics.different_pixels,0,'identical images have zero changed pixels');
  const changed={...source,pixels:Buffer.from(source.pixels)};changed.pixels[0]=10;
  assert.equal(differences(source,changed).metrics.different_pixels,1,'a changed channel counts one pixel');
  assert.equal(sideBySide(source,crop(source,{x:0,y:0,width:1,height:1})).width,11,'different dimensions are placed side by side without rescaling');
  const corrupt=Buffer.from(encode(source));corrupt[20]^=1;assert.throws(()=>decodeBuffer(corrupt),/CRC/,'corrupt source PNG is rejected');
  console.log('PASS comparison PNG, crop, dimension and difference self-checks');
}
const cases = [
  {name:'welcome',reference:'01-empty-latest-main.png',prototype:'19-welcome-windows-reference-crop.png',limitations:'Both are 980×820 main-area crops at x=300. The fixture model/environment text differs; left sidebar and Continue follow-up are not established.'},
  {name:'full-view',reference:'13-browser-full-view-clean.png',prototype:'02-full-view-reference-crop.png',limitations:'940×820 main-area crops at x=340. Prototype intentionally contains a typed draft and different send state; no sent-chat acceptance.'},
  {name:'settings-navigation',reference:'02-settings-nav-latest.png',prototype:'14-settings-nav-reference-crop.png',limitations:'Only the first 300×666 pixels of a 340px navigation rail. Cropped Coding entries do not establish full-nav equivalence.'},
  {name:'settings-general',reference:'32-settings-general-current.png',prototype:'settings-general-reference.png',limitations:'940×784 content crop at x=340,y=36. The folder label is synthetic; lower General/Composer rows and dependent controls require separate manual review.'},
  {name:'settings-appearance',reference:'31-settings-appearance-current.png',prototype:'settings-appearance-reference.png',limitations:'980×784 crop at x=300,y=36, including 40px of navigation. Advanced collapsed, System selected. This does not compare open menus or dark mode.'},
  {name:'settings-notifications',reference:'33-settings-notifications-current.png',prototype:'settings-notifications-reference.png',limitations:'940×784 top content crop. Local toggles do not demonstrate OS notifications or unreferenced menu states.'},
  {name:'settings-notifications-completion-menu',reference:'80-notifications-completion-menu-current.png',prototype:'settings-notifications-completion-menu-reference.png',limitations:'940×784 body crop, Only when unfocused selected. All three public menu choices are reference-backed; operating-system notification behavior is outside this design.'},
  {name:'settings-general-send-menu',reference:'82-general-send-menu-current.png',prototype:'settings-general-send-menu-reference.png',reference_crop:{x:0,y:0,width:940,height:762},prototype_crop:{x:0,y:22,width:940,height:762},limitations:'940×762 aligned crops; the reference menu state sits 22px above the prototype\'s maximum scroll, so both crops are shifted to align the same rows. Enter selected; caret denotes Control.'},
  {name:'settings-notifications-sound-menu',reference:'81-notifications-sound-menu-current.png',prototype:'settings-notifications-sound-menu-reference.png',limitations:'940×784 body crop, Default selected. Choose custom sound is referenced only as a menu command; the OS file picker remains unreferenced and is not opened by the prototype.'},
  {name:'settings-voice',reference:'34-settings-voice-current.png',prototype:'settings-voice-reference.png',limitations:'940×784 content crop showing unavailable dictation only. No recording or enabled-state evidence.'},
  {name:'settings-mini-pets',reference:'35-settings-mini-pets-current.png',prototype:'settings-mini-pets-reference.png',limitations:'940×784 top crop with Codex initially selected. Lower pet rows, wake/custom states and sizing need separate reference review.'},
  {name:'settings-shortcuts',reference:'36-settings-shortcuts-current.png',prototype:'settings-shortcuts-reference.png',limitations:'940×784 top content crop, All category and default bindings. All eight categories now have separate reference pairs; valid-recording/conflict after mutation still lacks original-app evidence.'},
  {name:'settings-computer-use',reference:'49-settings-computer-use-current.png',prototype:'settings-computer-use-reference.png',limitations:'940×564 crop from a 1280×600 viewport at x=340,y=36. Only unavailable Google Chrome state is referenced.'},
  {name:'settings-browser',reference:'50-settings-browser-current.png',prototype:'settings-browser-reference.png',limitations:'940×564 top crop from a 1280×600 viewport at x=340,y=36. Lower groups and candidate manager dialogs require separate references.'},
  {name:'scheduled',reference:'54-scheduled-main-current.png',prototype:'scheduled-reference.png',limitations:'940×784 main-area crop, empty task list. Created/edit/pause/delete details remain candidate local fixtures.'},
  {name:'scheduled-dialog',reference:'58-scheduled-dialog-current.png',prototype:'scheduled-dialog-reference.png',limitations:'Fixed 680×425 crop at prototype x=300,y=82; no image fitting/resizing. Inspect capture_geometry.subject for the actual dialog bounds and potential edge clipping. Time-zone/model strings are fixture-dependent.'},
  {name:'plugins-market',reference:'57-plugins-market-current.png',prototype:'plugins-reference.png',limitations:'940×784 top catalog crop, Plugins/Public. Lower categories, Skills, loading/error and installation confirmation states are not certified by this reference.'},
  {name:'plugins-slack',reference:'60-plugin-slack-detail-current.png',prototype:'plugins-slack-reference.png',limitations:'940×784 Slack detail crop before local install. Banner artwork is an approximation; account/installation states are not referenced.'},
  {name:'plugins-add-menu',reference:'61-plugins-add-menu-current.png',prototype:'plugins-add-menu.png',prototype_crop:{x:340,y:36,width:940,height:394},limitations:'940×394 top crop with Add menu open; Create plugin is disabled and Add a marketplace focused. Dialog and submission states are compared separately.'},
  {name:'plugins-marketplace-dialog',reference:'79-plugins-marketplace-dialog-content-current.png',prototype:'plugins-marketplace-dialog-reference.png',limitations:'Exact 600×416 empty-dialog crop with Source focused and Add marketplace disabled. Git ref and Sparse paths are placeholders. Submission/result states remain local candidates.'},
  {name:'plugins-marketplace-overlay',reference:'79-plugins-marketplace-dialog-current.png',prototype:'plugins-marketplace-overlay-reference.png',limitations:'680×584 crop at x=300,y=36 from the 1280×820 viewport. Includes partial catalog backdrop and centered dialog; source submit/network behavior is not referenced.'},
  {name:'settings-appearance-advanced',reference:'38-settings-appearance-advanced-current.png',prototype:'settings-appearance-advanced-reference.png',limitations:'940×784 top crop with Advanced expanded at scrollTop=0. Only the visible beginning of Advanced is compared, not its lower controls.'},
  {name:'settings-appearance-theme',reference:'46-settings-theme-dropdown-current.png',prototype:'settings-appearance-theme-reference.png',limitations:'Current Theme menu with Advanced expanded; keyboard focus ring may differ after pointer capture.'},
  {name:'settings-appearance-font',reference:'48-settings-font-dropdown-current.png',prototype:'settings-appearance-font-reference.png',limitations:'Current visible font-menu slice only; installed font inventory beyond this slice is unverified.'},
  {name:'settings-appearance-bottom',reference:'42-settings-appearance-advanced-bottom-current.png',prototype:'settings-appearance-bottom-reference.png',limitations:'Both scrolled to bottom. Exact document length/scrollbar and font metrics remain part of manual review.'},
  {name:'settings-mini-pets-lower',reference:'52-settings-pets-lower-current.png',prototype:'settings-mini-pets-lower-reference.png',limitations:'Both scrolled to bottom. Source excludes the private custom-pet folder path; prototype omits that private value.'},
  {name:'settings-browser-middle',reference:'68-settings-browser-middle-current.png',prototype:'settings-browser-middle-reference.png',limitations:'940×784 mid-page slice at the 1280×820 viewport, Local URL row anchored; destination values are local fixtures.'},
  {name:'settings-browser-lower',reference:'63-settings-browser-lower-current.png',prototype:'settings-browser-lower-reference.png',limitations:'Both scrolled to bottom. Only visible preference groups; personal data managers remain candidate dialogs.'},
  {name:'scheduled-advanced',reference:'59-scheduled-advanced-current.png',prototype:'scheduled-advanced-reference.png',limitations:'Dialog plus 40px of backdrop. Model and local-time text differ by environment; no scheduling execution.'},
  {name:'settings-general-middle',reference:'39-settings-general-middle-current.png',prototype:'settings-general-middle-reference.png',limitations:'940×784 middle slice anchored to Folder for chats outside projects; the synthetic folder path is shorter than the private reference path, so its truncation differs.'},
  {name:'settings-general-lower',reference:'37-settings-general-lower-current.png',prototype:'settings-general-lower-reference.png',limitations:'940×784 lower slice anchored to Launch at login; both capture the same lower General rows with synthetic folder values.'},
  {name:'settings-general-bottom',reference:'40-settings-general-bottom-current.png',prototype:'settings-general-bottom-reference.png',limitations:'Both scrolled to bottom. Visible General/Composer rows only; all preferences are local fixtures.'},
  {name:'plugins-market-lower',reference:'62-plugins-market-lower-current.png',prototype:'plugins-lower-reference.png',limitations:'Lower-market slice aligned to the first CircleCI row, with sticky header. Hidden categories and truncated descriptions remain unverified.'},
  ...['chat','voice','dots','navigation','browsers','documents','coding','other'].flatMap(category =>
    (['voice','dots'].includes(category) ? ['top'] : ['top','bottom']).map(position => ({
      name:`shortcuts-${category}-${position}`,reference:`70-shortcuts-${category}-${position}-current.png`,prototype:`shortcuts-${category}-${position}-reference.png`,
      limitations:`Public ${category} category at ${position==='top' ? 'scrollTop=0' : 'maximum scroll'}, 940×784 crop. Default visible bindings only; changed bindings and system shortcuts are not reference-certified.`,
    }))),
  ...['chat','browsers','coding','documents','navigation','other'].flatMap(category =>
    Array.from({length:6},(_,index) => ({
      name:`shortcuts-${category}-middle-${index+1}`,reference:`71-shortcuts-${category}-middle-${index+1}-current.png`,prototype:`shortcuts-${category}-middle-${index+1}-reference.png`,
      limitations:`Public ${category} category middle slice aligned to the same first visible row, 940×784 crop. Default visible bindings only; changed bindings and system shortcuts are not reference-certified.`,
    }))),
  {name:'shortcuts-editor',reference:'72-shortcuts-edit-new-chat-current.png',prototype:'shortcuts-editor-reference.png',limitations:'Chat category with first New chat binding in inline editing. No original binding was changed; valid recording and conflict feedback remain candidate interactions.'},
  {name:'shortcuts-search-recorder',reference:'73-shortcuts-search-recorder-current.png',prototype:'shortcuts-search-recorder-reference.png',limitations:'Chat category with empty shortcut-search recorder active. No reference settings were changed.'},
  {name:'shortcuts-documents-seam',reference:'74-shortcuts-documents-seam-current.png',prototype:'shortcuts-documents-seam-reference.png',limitations:'940×784 Documents slice with Numbered list anchored below the sticky search; the partially covered Bulleted list row checks seam layering only.'},
  ...['focus-tabs','go-to-chat','recent-chats','browser-link'].map(name => ({name:`shortcuts-menu-${name}`,reference:`75-shortcuts-${name}-menu-current.png`,prototype:`shortcuts-menu-${name}-reference.png`,limitations:'Read-only public selector menu. Same default selection and scroll-to-bottom state; no original binding changed.'})),
  {name:'shortcuts-customize-tabs',reference:'76-shortcuts-customize-tabs-current.png',prototype:'shortcuts-customize-tabs-reference.png',limitations:'Full 1280×784 window crop. Navigation category with Focus tab slots expanded and first four children visible; no binding was changed.'},
  {name:'shortcuts-customize-go-to-chat',reference:'77-shortcuts-customize-go-to-chat-current.png',prototype:'shortcuts-customize-go-to-chat-reference.png',limitations:'940×784 content crop scrolled to Focus tab 6. Focus tab and Go to chat groups expanded; no binding was changed.'},
  {name:'shortcuts-customize-recent-chats',reference:'77-shortcuts-customize-recent-chats-current.png',prototype:'shortcuts-customize-recent-chats-reference.png',limitations:'940×784 content crop scrolled to Go to chat 5. Go to chat and recent-chat groups expanded at default Alt/Ctrl+Alt presets; no binding was changed.'},
];
function main() {
  const args=process.argv.slice(2);
  if(args.includes('--self-test')) {assert.equal(args.length,1,'--self-test takes no file arguments');selfTest();return;}
  const mappingIndex=args.indexOf('--mapping');
  let mappingPath;
  if(mappingIndex>=0) {assert(args[mappingIndex+1] && !args[mappingIndex+1].startsWith('--'),'--mapping requires a JSON file');mappingPath=path.resolve(args[mappingIndex+1]);args.splice(mappingIndex,2);}
  assert(args.length<=2 && args.every(arg=>!arg.startsWith('--')),'Usage: compare.cjs [artifacts] [references] [--mapping mapping.json]');
  const artifactDir=path.resolve(args[0] || '.tmp-shots/design-codex-current'),referenceDir=path.resolve(args[1] || '.tmp-shots/codex-ui-reference-current'),output=path.join(artifactDir,'comparisons');
  fs.mkdirSync(output,{recursive:true});
  const report={scope:'Factual file/dimension/difference manifest. No automatic visual equivalence, similarity threshold, complete 1:1 or native acceptance.',artifact_directory:artifactDir,reference_directory:referenceDir,mapping:mappingPath || null,status:'complete',pairs:[],input_errors:[]};
  let entries=cases.map(item=>({...item})),captureResult;
  if(mappingPath) {
    try {
      const overrides=JSON.parse(fs.readFileSync(mappingPath,'utf8'));assert(Array.isArray(overrides),'mapping must be an array');
      const names=new Set();
      for(const entry of overrides) {
        assert(entry && typeof entry.name==='string' && /^[\w-]+$/.test(entry.name),'mapping name must be a safe filename stem');assert(!names.has(entry.name),'duplicate mapping name '+entry.name);names.add(entry.name);
        for(const field of ['reference','prototype']) if(entry[field]!==undefined) assert(typeof entry[field]==='string' && entry[field],'mapping file must be a nonempty string');
        const index=entries.findIndex(item=>item.name===entry.name);
        if(index<0) {assert(entry.reference && entry.prototype,'new mapping requires reference and prototype');entries.push({...entry});} else entries[index]={...entries[index],...entry};
      }
    } catch(error) {report.input_errors.push({file:mappingPath,error:error.message});}
  }
  const resultPath=path.join(artifactDir,'result.json');
  try {captureResult=JSON.parse(fs.readFileSync(resultPath,'utf8'));report.smoke={file:resultPath,status:captureResult.status,sources_unchanged:captureResult.sources_unchanged,source_sha256:captureResult.source_sha256};} catch(error) {report.input_errors.push({file:resultPath,error:error.message});}
  const digest=(file)=>crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex');
  for(const item of entries) {
    const record={...item,status:'pending',content_alignment:'manual_review_required',reference_path:path.resolve(referenceDir,item.reference),prototype_path:path.resolve(artifactDir,item.prototype),capture_geometry:captureResult?.capture_geometry?.find(capture=>capture.file===item.prototype) || null};
    report.pairs.push(record);
    // Remove stale products, so an incomplete new run cannot display an old difference as current evidence.
    const pairFile=`${item.name}-reference-left-prototype-right.png`,diffFile=`${item.name}-difference.png`;
    for(const filename of [pairFile,diffFile]) fs.rmSync(path.join(output,filename),{force:true});
    record.missing=[record.reference_path,record.prototype_path].filter(file=>!fs.existsSync(file));
    if(record.missing.length) {record.status='missing_files';continue;}
    try {
      record.reference_sha256=digest(record.reference_path);record.prototype_sha256=digest(record.prototype_path);
      record.capture_matches_manifest=record.capture_geometry?.sha256 ? record.capture_geometry.sha256===record.prototype_sha256 : null;
      record.capture_provenance=record.capture_matches_manifest===true ? 'bytes_match_current_smoke_capture' : record.capture_matches_manifest===false ? 'bytes_differ_from_smoke_capture' : 'not_verified_against_current_smoke_capture';
      const referenceSource=decode(record.reference_path),prototypeSource=decode(record.prototype_path);
      record.reference_source_dimensions={width:referenceSource.width,height:referenceSource.height};record.prototype_source_dimensions={width:prototypeSource.width,height:prototypeSource.height};
      const reference=crop(referenceSource,item.reference_crop),prototype=crop(prototypeSource,item.prototype_crop);
      record.reference_compared_dimensions={width:reference.width,height:reference.height};record.prototype_compared_dimensions={width:prototype.width,height:prototype.height};
      fs.writeFileSync(path.join(output,pairFile),encode(sideBySide(reference,prototype)));record.side_by_side=pairFile;
      record.dimensions_equal=reference.width===prototype.width && reference.height===prototype.height;
      if(!record.dimensions_equal) {record.status='dimension_mismatch';record.note='Side-by-side preserves each source size; no pixel-difference metric or inferred equivalence.';continue;}
      const diff=differences(reference,prototype);fs.writeFileSync(path.join(output,diffFile),encode(diff.image));record.difference=diffFile;record.metrics=diff.metrics;record.status='compared_not_accepted';
    } catch(error) {record.status='unreadable_or_invalid_input';record.error=error.message;}
  }
  report.counts=report.pairs.reduce((counts,pair)=>{counts[pair.status]=(counts[pair.status] || 0)+1;return counts;},{});
  if(report.input_errors.length || captureResult?.status!=='pass' || captureResult?.sources_unchanged!==true || report.pairs.some(pair=>pair.status!=='compared_not_accepted' || pair.capture_matches_manifest!==true)) {report.status='incomplete';process.exitCode=1;}
  fs.writeFileSync(path.join(output,'comparison.json'),JSON.stringify(report,null,2));console.log(JSON.stringify(report,null,2));
}
try {main();} catch(error) {console.error(error.stack);process.exitCode=1;}

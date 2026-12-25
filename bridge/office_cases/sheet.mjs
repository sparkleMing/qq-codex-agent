import fs from 'node:fs/promises';
import assert from 'node:assert/strict';
import {Workbook,SpreadsheetFile,FileBlob} from '@oai/artifact-tool';

const headers=['编号','品名','货位','数量','单价','金额','状态','备注','核验码'];
for(const [rich,n,deep] of [[false,8],[true,8],[false,46],[true,46],[true,8,true]]){
  const name=(deep?'deep':rich?'rich':'plain')+n;
  if(process.argv[2] && name!==process.argv[2]) continue;
  const wb=Workbook.create({defaultFont:'Arial Unicode MS',collaborationSchemaVersion:4});
  const s=wb.worksheets.add('清单'), r=a=>s.getRange(a);
  const h=rich?3:1, end=h+n, footer=end+1;
  s.showGridLines=false;
  const rows=Array.from({length:n},(_,i)=>{
    const k=i+1, id=String(k).padStart(3,'0');
    return ['R'+id,['卡纸','墨盒','铅笔','便签'][i%4],'0'+id,k+2,10+k/4,null,k%2?'在库':'待检',k%5?'常规':'到货后请核对数量及包装完整性','Z'+id];
  });
  r('A'+h+':I'+end).values=[headers,...rows];
  const widths=n>10?[14,15,14,11,14,16,13,38,14]:[11,10,10,8,10,12,10,27,11];
  widths.forEach((v,i)=>r('ABCDEFGHI'[i]+'1').format.columnWidth=v);
  const all=r('A1:I'+footer);
  all.format.font={name:'Arial Unicode MS',size:11,color:'#163554'};
  all.format.verticalAlignment='center';
  all.format.horizontalAlignment='center';
  all.format.rowHeight=24;
  const band=(a,color)=>{const q=r(a);q.format.fill=color;q.format.font={bold:true,color:'#FFFFFF',size:11,name:'Arial Unicode MS'};};
  band('A'+h+':I'+h,'#135268');
  r('H'+(h+1)+':H'+end).format.wrapText=true;
  r('E'+(h+1)+':F'+footer).setNumberFormat('#,##0.00');
  r('C'+(h+1)+':C'+end).setNumberFormat('@');
  r('F'+(h+1)+':F'+end).formulas=rows.map((_,i)=>['=D'+(h+i+1)+'*E'+(h+i+1)]);
  r('A'+footer).values=[['合计']];
  r('F'+footer).formulas=[['=SUM(F'+(h+1)+':F'+end+')']];
  r('A'+footer+':I'+footer).format.fill='#DCF0ED';
  if(rich){
    for(const [a,t] of [['A1:I1','仓储物资核对表'],['A2:C2','物资信息'],['D2:F2','数额'],['G2:I2','验收']]){
      s.mergeCells(a);r(a.split(':')[0]).values=[[t]];
    }
    band('A1:I1','#15304B');band('A2:I2','#157E80');r('A1:I1').format.rowHeight=32;
    r('A1').format.font.size=16;
    for(const col of ['A','C','G','I'])r(col+(h+1)+':'+col+end).format.fill='#EAF4F6';
    r('D'+(h+1)+':E'+end).format.font.color='#175EC0';
    r('F'+(h+1)+':F'+end).format.font.bold=true;
    r('A'+(h+5)+':I'+(h+5)).format.rowHeight=36;
    r('G'+(h+1)+':G'+end).dataValidation={rule:{type:'list',values:['在库','待检','已验']}};
    r('A'+h+':I'+footer).format.borders={insideHorizontal:{style:'thin',color:'#ADC9D4'},insideVertical:{style:'thin',color:'#ADC9D4'}};
    s.freezePanes.freezeRows(h);
  }
  if(deep){
    const summary=wb.worksheets.add('汇总'), t=a=>summary.getRange(a);
    summary.showGridLines=false;
    summary.mergeCells('A1:C1');
    t('A1').values=[['库房对账汇总']];
    t('A2:B5').values=[['指标','结果'],['总金额',null],['R007 数量',null],['记录数',null]];
    t('C2:C5').values=[['口径'],['引用清单合计'],['按编号跟踪'],['按数量列统计']];
    t('B3:B5').formulas=[["='清单'!F12"],["='清单'!D10"],["=COUNT('清单'!D4:D11)"]];
    const block=t('A1:C5');
    block.format.columnWidth=20;block.format.rowHeight=26;
    block.format.horizontalAlignment='center';block.format.verticalAlignment='center';
    block.format.font={name:'Arial Unicode MS',size:11,color:'#15304B'};
    t('A1:C2').format.fill='#135268';t('A1:C2').format.font.color='#FFFFFF';
    t('A1:C2').format.font.bold=true;t('B3:B5').format.fill='#D6EEEC';
    t('B3').setNumberFormat('#,##0.00');
    r('D4:D11').conditionalFormats.add('cellIs',{operator:'lessThan',formula:6,format:{fill:'#FFDBA6'}});
    assert.equal(t('B3').values[0][0],589);
  }
  wb.recalculate();
  const expected=rows.reduce((a,v)=>a+v[3]*v[4],0);
  assert.equal(r('F'+footer).values[0][0],expected);
  const file='samples/'+name+'.xlsx';
  await(await SpreadsheetFile.exportXlsx(wb)).save(file);
  const back=await SpreadsheetFile.importXlsx(await FileBlob.load(file));
  const sheet=back.worksheets.getItem('清单');
  assert.equal(sheet.getRange('C'+(h+1)).values[0][0],'0001');
  assert.equal(sheet.getRange('F'+footer).values[0][0],expected);
  const inspection=await back.inspect({kind:'table',range:'清单!A1:I7',include:'values,formulas',maxChars:1200});
  const errors=await back.inspect({kind:'match',searchTerm:'#REF!|#DIV/0!|#VALUE!|#NAME\\?|#N/A|#NUM!|#NULL!|#SPILL!|#CALC!',options:{useRegex:true,maxResults:20}});
  await fs.writeFile('renders/'+name+'.log',inspection.ndjson+'\n'+errors.ndjson);
  const png=await back.render({sheetName:'清单',range:'A1:I'+Math.min(footer,12),scale:1,format:'png'});
  await fs.writeFile('renders/'+name+'.png',new Uint8Array(await png.arrayBuffer()));
  console.log(name,expected);
}
